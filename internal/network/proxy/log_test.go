package proxy

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLogger_Log(t *testing.T) {
	now := time.Date(2026, 6, 17, 12, 0, 0, 0, time.UTC)

	for _, tc := range []struct {
		name     string
		entry    Entry
		wantLine string
	}{
		{
			name: "allowed https request",
			entry: Entry{
				Protocol: ProtocolHTTPS,
				Host:     "api.example.test",
				Port:     "443",
				Decision: DecisionAllow,
				Enforced: true,
			},
			wantLine: "proto=https host=api.example.test port=443 decision=allow",
		},
		{
			name: "denied http request",
			entry: Entry{
				Protocol: ProtocolHTTP,
				Host:     "evil.test",
				Port:     "443",
				Decision: DecisionDeny,
				Enforced: true,
			},
			wantLine: "proto=http host=evil.test port=443 decision=deny",
		},
		{
			name: "monitor mode marks the request",
			entry: Entry{
				Protocol: ProtocolHTTPS,
				Host:     "evil.test",
				Port:     "443",
				Decision: DecisionDeny,
			},
			wantLine: "proto=https host=evil.test port=443 decision=deny monitor=true",
		},
		{
			name: "intercepted tunnel is tagged",
			entry: Entry{
				Protocol:    ProtocolHTTPS,
				Host:        "api.example.test",
				Port:        "443",
				Decision:    DecisionAllow,
				Enforced:    true,
				Intercepted: true,
			},
			wantLine: "proto=https host=api.example.test port=443 decision=allow intercepted=true",
		},
		{
			name: "reason is tagged and the error stays out of the human line",
			entry: Entry{
				Protocol: ProtocolHTTPS,
				Host:     "api.example.test",
				Port:     "443",
				Decision: DecisionDeny,
				Enforced: true,
				Reason:   ReasonBlockedAddr,
				Error:    "test-error",
			},
			wantLine: "proto=https host=api.example.test port=443 decision=deny reason=blocked-address",
		},
		{
			name: "refused path is shown after the port",
			entry: Entry{
				Protocol: ProtocolHTTPS,
				Host:     "raw.example.test",
				Port:     "443",
				Decision: DecisionDeny,
				Enforced: true,
				Path:     "/other",
				Reason:   ReasonPathBlocked,
			},
			wantLine: "proto=https host=raw.example.test port=443 path=/other decision=deny reason=path-blocked",
		},
		{
			name: "refused method is shown before the path",
			entry: Entry{
				Protocol: ProtocolHTTPS,
				Host:     "registry.example.test",
				Port:     "443",
				Decision: DecisionDeny,
				Enforced: true,
				Method:   "PUT",
				Path:     "/v2/app",
				Reason:   ReasonPullOnly,
			},
			wantLine: "proto=https host=registry.example.test port=443 method=PUT path=/v2/app decision=deny reason=pull-only",
		},
		{
			name: "upstream connect time is shown last",
			entry: Entry{
				Protocol:              ProtocolHTTPS,
				Host:                  "api.example.test",
				Port:                  "443",
				Decision:              DecisionAllow,
				Enforced:              true,
				UpstreamConnectMillis: 42,
			},
			wantLine: "proto=https host=api.example.test port=443 decision=allow upstream_connect_ms=42",
		},
	} {
		t.Run("records "+tc.name, func(t *testing.T) {
			// Arrange
			var jsonBuf bytes.Buffer
			humanBuf := stubSlog(t, time.UTC)
			logger := NewLogger(&jsonBuf)
			logger.now = func() time.Time { return now }

			// Act
			logger.Log(tc.entry)

			// Assert
			var got Entry
			require.NoError(t, json.Unmarshal(jsonBuf.Bytes(), &got))
			want := tc.entry
			want.Time = now
			assert.Equal(t, want, got)
			assert.Equal(t, 1, strings.Count(jsonBuf.String(), "\n"))
			assert.Equal(t, "time=2026-06-17T12:00:00.000Z level=INFO msg=request "+tc.wantLine+"\n", humanBuf.String())
		})
	}

	t.Run("nil file writes no JSON but still logs the request", func(t *testing.T) {
		// Arrange
		buf := stubSlog(t, time.UTC)
		logger := NewLogger(nil)
		logger.now = func() time.Time { return now }

		// Act
		logger.Log(Entry{
			Protocol: ProtocolHTTPS,
			Host:     "api.example.test",
			Port:     "443",
			Decision: DecisionAllow,
			Enforced: true,
		})

		// Assert
		assert.Equal(t, "time=2026-06-17T12:00:00.000Z level=INFO msg=request proto=https host=api.example.test port=443 decision=allow\n", buf.String())
	})
}

func TestLogger_Log_longValues(t *testing.T) {
	// Arrange
	var jsonBuf bytes.Buffer
	humanBuf := stubSlog(t, time.UTC)
	logger := NewLogger(&jsonBuf)
	// JSON escapes < to 6 bytes
	long := strings.Repeat("<", 70_000)

	// Act
	logger.Log(Entry{
		Host:  long,
		Port:  long,
		Path:  long,
		Error: long,
	})

	// Assert
	assert.Less(t, jsonBuf.Len(), bufio.MaxScanTokenSize)

	var got Entry
	require.NoError(t, json.Unmarshal(jsonBuf.Bytes(), &got))
	wantHost := long[:maxLoggedHost] + "..."
	wantPath := long[:maxLoggedPath] + "..."
	assert.Equal(t, Entry{
		Time:  got.Time,
		Host:  wantHost,
		Port:  wantHost,
		Path:  wantPath,
		Error: wantPath,
	}, got)
	assert.Contains(t, humanBuf.String(), "host="+wantHost+" port="+wantHost+" path="+wantPath+" ")
}

func TestDisplayHost(t *testing.T) {
	t.Run("plain host is unchanged", func(t *testing.T) {
		// Act
		host := DisplayHost("api.example.test")

		// Assert
		assert.Equal(t, "api.example.test", host)
	})

	t.Run("non-printable or non-ASCII host is quoted", func(t *testing.T) {
		for _, raw := range []string{"evil\u202e.test", "evil.test\tok", "b\u00fccher.test"} {
			// Act
			host := DisplayHost(raw)

			// Assert
			assert.Equal(t, strconv.QuoteToASCII(raw), host, raw)
		}
	})
}

func TestNewLogHandler(t *testing.T) {
	// Arrange
	var buf bytes.Buffer
	l := slog.New(NewLogHandler(&buf, time.FixedZone("", 2*60*60)))
	r := slog.NewRecord(time.Date(2026, 6, 17, 12, 0, 0, 0, time.UTC), slog.LevelWarn, "could not remove secret file", 0)

	// Act
	err := l.Handler().Handle(context.Background(), r)

	// Assert
	require.NoError(t, err)
	assert.Equal(t, "time=2026-06-17T14:00:00.000+02:00 level=WARN msg=\"could not remove secret file\"\n", buf.String())
}

func Test_httpErrorLog(t *testing.T) {
	// Arrange
	buf := stubSlog(t, time.UTC)

	// Act
	httpErrorLog().Print("http: TLS handshake error")

	// Assert
	assert.Contains(t, buf.String(), `level=ERROR msg="http: TLS handshake error"`)
}

func Test_Entry_refused(t *testing.T) {
	cases := map[string]struct {
		monitor      bool
		wantEnforced bool
	}{
		"enforced":     {false, true},
		"monitor mode": {true, false},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			// Arrange
			entry := Entry{Host: "api.example.test", Decision: DecisionAllow}

			// Act
			got := entry.refused(ReasonPathBlocked, c.monitor)

			// Assert
			assert.Equal(t, DecisionDeny, got.Decision)
			assert.Equal(t, c.wantEnforced, got.Enforced)
			assert.Equal(t, ReasonPathBlocked, got.Reason)
		})
	}
}

func Test_Entry_closed(t *testing.T) {
	// Arrange
	entry := Entry{
		Host:                  "api.example.test",
		Decision:              DecisionAllow,
		UpstreamConnectMillis: 42,
		DNSMillis:             40,
		HandshakeMillis:       12,
	}

	// Act
	got := entry.closed(time.Now().Add(-2 * time.Second))

	// Assert
	assert.Equal(t, EventClose, got.Event)
	assert.GreaterOrEqual(t, got.DurationMillis, int64(2000))
	assert.Zero(t, got.UpstreamConnectMillis)
	assert.Zero(t, got.DNSMillis)
	assert.Zero(t, got.HandshakeMillis)
	assert.Equal(t, "api.example.test", got.Host)
}

func Test_timingAttrs(t *testing.T) {
	for _, tc := range []struct {
		name  string
		entry Entry
		want  []slog.Attr
	}{
		{
			name:  "connect and dns time",
			entry: Entry{UpstreamConnectMillis: 42, DNSMillis: 40},
			want:  []slog.Attr{slog.Int64("upstream_connect_ms", 42), slog.Int64("dns_ms", 40)},
		},
		{
			name:  "client handshake time",
			entry: Entry{HandshakeMillis: 12},
			want:  []slog.Attr{slog.Int64("handshake_ms", 12)},
		},
		{
			name:  "intercepted tunnel closing with its duration only",
			entry: Entry{Event: EventClose, DurationMillis: 1500},
			want:  []slog.Attr{slog.Int64("duration_ms", 1500)},
		},
		{
			name:  "plain tunnel closing with what it carried",
			entry: Entry{Event: EventClose, DurationMillis: 1500, BytesSent: 10, BytesReceived: 20, ClosedBy: ClosedByUpstream},
			want: []slog.Attr{
				slog.Int64("duration_ms", 1500),
				slog.Int64("bytes_sent", 10),
				slog.Int64("bytes_received", 20),
				slog.String("closed_by", "upstream"),
			},
		},
		{
			name:  "nothing unset",
			entry: Entry{},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			got := timingAttrs(tc.entry)

			// Assert
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestLoggedReady(t *testing.T) {
	for _, tc := range []struct {
		name string
		logs string
		want bool
	}{
		{name: "ready line", logs: "level=WARN msg=other\nlevel=INFO msg=listening addr=[::]:3128\n", want: true},
		{name: "other lines only", logs: "level=ERROR msg=\"load proxy CA: bad key\"\n"},
		{name: "no logs"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			got := LoggedReady(tc.logs)

			// Assert
			assert.Equal(t, tc.want, got)
		})
	}
}
