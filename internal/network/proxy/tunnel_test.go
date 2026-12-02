package proxy

import (
	"bufio"
	"bytes"
	"crypto/tls"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// slowWriter discards writes after delay, like a log file on a slow mount.
type slowWriter struct {
	delay time.Duration
}

// hijackRecorder is a ResponseWriter whose Hijack hands out conn.
type hijackRecorder struct {
	*httptest.ResponseRecorder
	conn net.Conn
}

func (h hijackRecorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	return h.conn, bufio.NewReadWriter(bufio.NewReader(h.conn), bufio.NewWriter(h.conn)), nil
}

func (w slowWriter) Write(p []byte) (int, error) {
	time.Sleep(w.delay)
	return len(p), nil
}

// BenchmarkServer_tunnelConcurrent opens concurrent tunnels with a 2ms log write, so log waits on the handshake path show.
func BenchmarkServer_tunnelConcurrent(b *testing.B) {
	const tunnels = 32
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "hello")
	}))
	b.Cleanup(upstream.Close)
	upstreamURL, err := url.Parse(upstream.URL)
	require.NoError(b, err)
	host, port := splitHostPort(upstreamURL.Host)

	prevPorts, prevSlog := DefaultPorts, slog.Default()
	DefaultPorts = []string{port}
	slog.SetDefault(slog.New(slog.DiscardHandler))
	b.Cleanup(func() { DefaultPorts = prevPorts; slog.SetDefault(prevSlog) })

	server := allowLocal(NewServer(NewAllowlist(hostRules(host)), NewLogger(slowWriter{delay: 2 * time.Millisecond}), false, nil))
	proxy := httptest.NewServer(server)
	b.Cleanup(proxy.Close)
	proxyURL, err := url.Parse(proxy.URL)
	require.NoError(b, err)

	transport := upstream.Client().Transport.(*http.Transport).Clone()
	transport.Proxy = http.ProxyURL(proxyURL)
	transport.DisableKeepAlives = true // a tunnel per request
	client := &http.Client{Transport: transport}

	for b.Loop() {
		var wg sync.WaitGroup
		for range tunnels {
			wg.Go(func() {
				resp, err := client.Get(upstream.URL)
				if err != nil {
					b.Error(err)
					return
				}
				_, _ = io.Copy(io.Discard, resp.Body)
				_ = resp.Body.Close()
			})
		}
		wg.Wait()
	}
}

func Test_Server_acceptTunnel(t *testing.T) {
	entry := Entry{Host: "api.example.test", Decision: DecisionAllow}

	t.Run("answers 200 on the hijacked conn", func(t *testing.T) {
		// Arrange
		client, server := net.Pipe()
		defer client.Close() //nolint:errcheck
		s := NewServer(NewAllowlist(nil), NewLogger(nil), false, nil)
		reply := make(chan string, 1)
		go func() {
			buf := make([]byte, len(connectEstablished))
			_, _ = io.ReadFull(client, buf)
			reply <- string(buf)
		}()

		// Act
		conn, ok := s.acceptTunnel(hijackRecorder{httptest.NewRecorder(), server}, entry)

		// Assert
		require.True(t, ok)
		defer conn.Close() //nolint:errcheck
		assert.Equal(t, connectEstablished, <-reply)
	})

	t.Run("client gone before the reply is logged without a reason", func(t *testing.T) {
		// Arrange
		client, server := net.Pipe()
		_ = client.Close()
		var logBuf bytes.Buffer
		s := NewServer(NewAllowlist(nil), NewLogger(&logBuf), false, nil)

		// Act
		_, ok := s.acceptTunnel(hijackRecorder{httptest.NewRecorder(), server}, entry)

		// Assert
		assert.False(t, ok)
		assert.Contains(t, logBuf.String(), `"host":"api.example.test"`)
		assert.NotContains(t, logBuf.String(), `"reason"`)
	})
}

func Test_bufferedConn_Read(t *testing.T) {
	// Arrange
	client, server := net.Pipe()
	defer client.Close() //nolint:errcheck
	reader := bufio.NewReader(strings.NewReader("buffered|"))
	_, _ = reader.Peek(1)
	conn := &bufferedConn{Conn: server, reader: reader}
	go func() { _, _ = client.Write([]byte("conn")) }()

	// Act
	got := make([]byte, len("buffered|conn"))
	_, err := io.ReadFull(conn, got)

	// Assert
	require.NoError(t, err)
	assert.Equal(t, "buffered|conn", string(got))
}

func Test_splice(t *testing.T) {
	for _, tc := range []struct {
		name         string
		closeClient  bool
		wantClosedBy ClosedBy
	}{
		{name: "client closing first", closeClient: true, wantClosedBy: ClosedByClient},
		{name: "upstream closing first", wantClosedBy: ClosedByUpstream},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			client, clientSide := net.Pipe()
			upstreamSide, upstream := net.Pipe()
			defer client.Close()   //nolint:errcheck
			defer upstream.Close() //nolint:errcheck
			result := make(chan splicedBytes, 1)
			go func() { result <- splice(clientSide, upstreamSide) }()

			// Act
			go func() { _, _ = client.Write([]byte("ping")) }()
			fromClient := make([]byte, 4)
			_, errUpstream := io.ReadFull(upstream, fromClient)
			go func() { _, _ = upstream.Write([]byte("pong!")) }()
			fromUpstream := make([]byte, 5)
			_, errClient := io.ReadFull(client, fromUpstream)
			if tc.closeClient {
				_ = client.Close()
			} else {
				_ = upstream.Close()
			}
			got := <-result

			// Assert
			require.NoError(t, errUpstream)
			require.NoError(t, errClient)
			assert.Equal(t, "ping", string(fromClient))
			assert.Equal(t, "pong!", string(fromUpstream))
			assert.Equal(t, splicedBytes{sent: 4, received: 5, closedBy: tc.wantClosedBy}, got)
		})
	}
}

func Test_clientClosed(t *testing.T) {
	t.Run("hang-ups count as closed", func(t *testing.T) {
		for _, err := range []error{
			fmt.Errorf("client handshake for example.test: %w", io.EOF),
			io.ErrUnexpectedEOF,
			&net.OpError{Op: "read", Err: os.NewSyscallError("read", syscall.ECONNRESET)},
			syscall.EPIPE,
		} {
			// Act
			closed := clientClosed(err)

			// Assert
			assert.True(t, closed, err.Error())
		}
	})

	t.Run("tls error is not closed", func(t *testing.T) {
		// Arrange
		err := fmt.Errorf("client handshake for example.test: %w", tls.AlertError(20))

		// Act
		closed := clientClosed(err)

		// Assert
		assert.False(t, closed)
	})
}

func Test_splicedBytes_closeEntry(t *testing.T) {
	// Arrange
	carried := splicedBytes{sent: 10, received: 20, closedBy: ClosedByClient}
	entry := Entry{Host: "api.example.test", UpstreamConnectMillis: 42}

	// Act
	got := carried.closeEntry(entry, time.Now())

	// Assert
	got.DurationMillis = 0 // closed's to test
	assert.Equal(t, Entry{Event: EventClose, Host: "api.example.test", BytesSent: 10, BytesReceived: 20, ClosedBy: ClosedByClient}, got)
}
