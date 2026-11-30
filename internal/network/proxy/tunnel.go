package proxy

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"syscall"
	"time"
)

// connectEstablished answers a CONNECT the proxy takes over, before the tunnel's first byte.
const connectEstablished = "HTTP/1.1 200 Connection Established\r\n\r\n"

// bufferedConn reads what the HTTP server buffered past the CONNECT, such as a pipelined ClientHello, before the conn.
type bufferedConn struct {
	net.Conn
	reader *bufio.Reader
}

// splicedBytes is what a tunnel carried and which side ended it.
type splicedBytes struct {
	sent     int64 // client to upstream
	received int64 // upstream to client
	closedBy ClosedBy
}

// closeEntry returns entry's closing entry for a tunnel open since start that carried b.
func (b splicedBytes) closeEntry(entry Entry, start time.Time) Entry {
	closed := entry.closed(start)
	closed.BytesSent = b.sent
	closed.BytesReceived = b.received
	closed.ClosedBy = b.closedBy
	return closed
}

// Read drains the buffered bytes, then reads the conn.
func (c *bufferedConn) Read(p []byte) (int, error) {
	if c.reader.Buffered() > 0 {
		return c.reader.Read(p)
	}
	return c.Conn.Read(p)
}

// tunnel splices the CONNECT to entry's host once its TLS server name checks out.
func (s *Server) tunnel(w http.ResponseWriter, r *http.Request, entry Entry) {
	start := time.Now()
	upstream, entry, err := s.dialUpstream(r, entry)
	if err != nil {
		s.refuseUpstream(w, entry, err)
		return
	}
	defer func() { _ = upstream.Close() }()

	client, ok := s.acceptTunnel(w, entry)
	if !ok {
		return
	}
	defer func() { _ = client.Close() }()

	hello, entry, ok := s.checkServerName(client, entry)
	if !ok {
		s.logger.Log(entry)
		return
	}
	if !s.forwardHello(upstream, hello, entry) {
		return
	}

	carried := splice(client, upstream)
	carried.sent += int64(len(hello))
	s.logger.Log(carried.closeEntry(entry, start))
}

// dialUpstream connects to entry's host, adding the connect and DNS time to entry.
func (s *Server) dialUpstream(r *http.Request, entry Entry) (net.Conn, Entry, error) {
	ctx, timing := withDialTiming(s.upstreamContext(r, entry.Host))
	conn, err := s.upstream.dialer.DialContext(ctx, "tcp", net.JoinHostPort(entry.Host, entry.Port)) // NOSONAR - allowlisted host, address guard in the dialer
	entry.UpstreamConnectMillis = timing.elapsedMillis()
	entry.DNSMillis = timing.dnsMillis()
	return conn, entry, err
}

// forwardHello writes the ClientHello upstream, then logs entry, so a slow log doesn't delay the handshake.
func (s *Server) forwardHello(upstream net.Conn, hello []byte, entry Entry) bool {
	_, err := upstream.Write(hello)
	s.logger.Log(entry)
	return err == nil
}

// acceptTunnel hijacks the CONNECT and answers 200; on failure it logs and closes.
func (s *Server) acceptTunnel(w http.ResponseWriter, entry Entry) (net.Conn, bool) {
	client, err := hijack(w)
	if err != nil {
		s.failProxy(w, entry, err)
		return nil, false
	}

	if _, err := io.WriteString(client, connectEstablished); err != nil {
		_ = client.Close()
		s.logger.Log(entry)
		return nil, false
	}
	return client, true
}

// hijack takes over the underlying TCP connection from the ResponseWriter for a CONNECT tunnel.
func hijack(w http.ResponseWriter) (net.Conn, error) {
	hj, ok := w.(http.Hijacker)
	if !ok {
		return nil, fmt.Errorf("connection does not support hijacking")
	}

	conn, rw, err := hj.Hijack()
	if err != nil {
		return nil, fmt.Errorf("hijack: %w", err)
	}
	if rw.Reader.Buffered() > 0 {
		return &bufferedConn{Conn: conn, reader: rw.Reader}, nil
	}
	return conn, nil
}

// splice copies both ways until either side ends, then closes both.
func splice(client, upstream net.Conn) splicedBytes {
	var carried splicedBytes
	done := make(chan ClosedBy, 2)

	go func() {
		carried.sent, _ = io.Copy(upstream, client)
		done <- ClosedByClient
	}()
	go func() {
		carried.received, _ = io.Copy(client, upstream)
		done <- ClosedByUpstream
	}()

	carried.closedBy = <-done
	_ = client.Close()
	_ = upstream.Close()
	<-done
	return carried
}

// clientClosed reports whether a conn error outside a request means the client hung up.
func clientClosed(err error) bool {
	return errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.EPIPE)
}
