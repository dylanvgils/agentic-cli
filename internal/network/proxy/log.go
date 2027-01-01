package proxy

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/dylanvgils/agentic-cli/internal/infra/textutil"
)

const (
	// maxLoggedHost is the most bytes of a host, port or method the log keeps.
	maxLoggedHost = 256

	// maxLoggedPath is the most bytes of a path or error the log keeps.
	maxLoggedPath = 2048
)

const (
	DecisionAllow Decision = "allow"
	DecisionDeny  Decision = "deny"
)

const (
	// EventClose marks a tunnel's closing entry.
	EventClose Event = "close"

	// EventLogin marks a tunnel's first request with a registry login.
	EventLogin Event = "login"
)

const (
	ClosedByClient   ClosedBy = "client"
	ClosedByUpstream ClosedBy = "upstream"
)

const (
	ProtocolHTTP  Protocol = "http"
	ProtocolHTTPS Protocol = "https"
)

// Log reasons say why an allowed host was still refused or failed.
const (
	// ReasonBlockedAddr is an allowed host refused by the address guard.
	ReasonBlockedAddr Reason = "blocked-address"

	// ReasonUpstreamFailed is an allowed request the upstream couldn't serve, with the detail in Entry.Error.
	ReasonUpstreamFailed Reason = "upstream-failed"

	// ReasonProxyFailed is an allowed connection the proxy couldn't set up itself, such as a TLS handshake the client
	// rejected, with the detail in Entry.Error.
	ReasonProxyFailed Reason = "proxy-failed"

	// ReasonClientClosed is an allowed tunnel the client closed before or during the TLS handshake, or an intercepted
	// request the client cancelled before the response, with the detail in Entry.Error.
	ReasonClientClosed Reason = "client-closed"

	// ReasonSNIMismatch is a tunnel to an allowed host whose TLS server name (SNI) names another host, or that doesn't
	// start with TLS, with the name or error in Entry.Error.
	ReasonSNIMismatch Reason = "sni-mismatch"

	// ReasonPathBlocked is a request to a path rule host for a path none of its rules allows, with the path in Entry.Path,
	// or a tunnel to one the proxy couldn't decrypt to check.
	ReasonPathBlocked Reason = "path-blocked"

	// ReasonPullOnly is a non-pull request or plain tunnel to a pull-only registry.
	ReasonPullOnly Reason = "pull-only"

	// ReasonForeignCredential is a credential other than the placeholder.
	ReasonForeignCredential Reason = "foreign-credential"

	// ReasonNoPlaceholder is a closed credential tunnel the upstream rejected (401/403) and whose requests never carried
	// the placeholder. It repeats the tunnel's entry rather than counting a new attempt.
	ReasonNoPlaceholder Reason = "no-placeholder"

	// ReasonNoLogin is ReasonNoPlaceholder for a registry.
	ReasonNoLogin Reason = "no-login"
)

// Decision records whether a connection attempt was permitted.
type Decision string

// Reason records why an allowed host was still refused or failed.
type Reason string

// Event is what an entry records; empty for an attempt.
type Event string

// ClosedBy is the side that ended a tunnel.
type ClosedBy string

// Protocol records how the client reached the proxy: an HTTP CONNECT tunnel (HTTPS) or a plain HTTP forward.
type Protocol string

// Entry is a single structured access-log record, emitted as one JSON line per connection attempt.
type Entry struct {
	Time time.Time `json:"time"`
	// Event is EventClose on a tunnel's closing entry, which repeats its attempt's fields.
	Event    Event    `json:"event,omitempty"`
	Protocol Protocol `json:"protocol"`
	Host     string   `json:"host"`
	Port     string   `json:"port"`
	Decision Decision `json:"decision"`
	// Enforced reports whether Decision was acted on; monitor mode only logs most denials.
	Enforced bool `json:"enforced"`
	// Intercepted reports whether the tunnel was TLS-terminated for a credential or path rule host; not whether a secret
	// was swapped in.
	Intercepted bool `json:"intercepted,omitempty"`
	// Method is the request method a pull-only registry refused.
	Method string `json:"method,omitempty"`
	// HasAuthorization reports whether the refused request had an Authorization header.
	HasAuthorization bool `json:"has_authorization,omitempty"`
	// Path is a refused request's escaped path, without the query, which can carry tokens.
	Path string `json:"path,omitempty"`
	// Reason says why an allowed host was still refused or failed, e.g. ReasonBlockedAddr.
	Reason Reason `json:"reason,omitempty"`
	// Error is the upstream or proxy failure detail, kept out of the response to the tool; never in the human line.
	Error string `json:"error,omitempty"`
	// UpstreamConnectMillis is how long a tunnel's upstream DNS lookup and connect took; omitted under 1ms.
	UpstreamConnectMillis int64 `json:"upstream_connect_ms,omitempty"`
	// DNSMillis is the DNS part of UpstreamConnectMillis.
	DNSMillis int64 `json:"dns_ms,omitempty"`
	// HandshakeMillis is how long a decrypted tunnel's client TLS handshake took, or took to fail.
	HandshakeMillis int64 `json:"handshake_ms,omitempty"`
	// DurationMillis is how long a closed tunnel was open.
	DurationMillis int64 `json:"duration_ms,omitempty"`
	// BytesSent, BytesReceived and ClosedBy describe a closed plain tunnel.
	BytesSent     int64    `json:"bytes_sent,omitempty"`
	BytesReceived int64    `json:"bytes_received,omitempty"`
	ClosedBy      ClosedBy `json:"closed_by,omitempty"`
}

// Logger writes each entry as a UTC JSON line to an optional file and as a slog "request" record. Concurrency-safe.
type Logger struct {
	mutex   sync.Mutex
	encoder *json.Encoder // nil when no JSON destination is configured
	now     func() time.Time
}

// closed returns e as its tunnel's closing entry, open since start.
func (e Entry) closed(start time.Time) Entry {
	e.Event = EventClose
	e.DurationMillis = time.Since(start).Milliseconds()
	e.UpstreamConnectMillis = 0
	e.DNSMillis = 0
	e.HandshakeMillis = 0
	return e
}

// failed returns e as ended for reason by err.
func (e Entry) failed(reason Reason, err error) Entry {
	e.Reason = reason
	e.Error = err.Error()
	return e
}

// refused returns e denied for reason and enforced.
func (e Entry) refused(reason Reason) Entry {
	e.Decision = DecisionDeny
	e.Enforced = true
	e.Reason = reason
	return e
}

// bounded returns e with the values the tool controls cut to a fixed size.
func (e Entry) bounded() Entry {
	e.Host = textutil.Truncate(e.Host, maxLoggedHost)
	e.Port = textutil.Truncate(e.Port, maxLoggedHost)
	e.Method = textutil.Truncate(e.Method, maxLoggedHost)
	e.Path = textutil.Truncate(e.Path, maxLoggedPath)
	e.Error = textutil.Truncate(e.Error, maxLoggedPath)
	return e
}

// NewLogHandler returns the handler for everything the proxy logs: key=value text lines on w, with times in location.
func NewLogHandler(w io.Writer, location *time.Location) slog.Handler {
	return slog.NewTextHandler(w, &slog.HandlerOptions{
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if a.Key == slog.TimeKey && len(groups) == 0 {
				a.Value = slog.TimeValue(a.Value.Time().In(location))
			}
			return a
		},
	})
}

// NewLogger returns a Logger writing JSON to file (nil for none).
func NewLogger(file io.Writer) *Logger {
	l := &Logger{now: time.Now}
	if file != nil {
		l.encoder = json.NewEncoder(file)
	}
	return l
}

// Log records a single connection attempt with its long values cut, stamped with the current time.
func (l *Logger) Log(entry Entry) {
	l.mutex.Lock()
	defer l.mutex.Unlock()

	logged := entry.bounded()
	logged.Time = l.now().UTC()

	if l.encoder != nil {
		_ = l.encoder.Encode(logged)
	}

	_ = slog.Default().Handler().Handle(context.Background(), requestRecord(logged))
}

// DisplayHost quotes host for a terminal when it isn't printable ASCII, so bidi tricks can't spoof the line.
func DisplayHost(host string) string {
	for _, c := range host {
		if c <= ' ' || c > '~' {
			return strconv.QuoteToASCII(host)
		}
	}
	return host
}

// LoggedReady reports whether the proxy's text log output has its ready line.
func LoggedReady(logs string) bool {
	return strings.Contains(logs, "msg="+ReadyMessage+" ")
}

// requestRecord returns entry as an info "request" record stamped with its time, its flags only when set.
func requestRecord(entry Entry) slog.Record {
	r := slog.NewRecord(entry.Time, slog.LevelInfo, "request", 0)
	if entry.Event != "" {
		r.AddAttrs(slog.String("event", string(entry.Event)))
	}
	r.AddAttrs(
		slog.String("proto", string(entry.Protocol)),
		slog.String("host", entry.Host),
		slog.String("port", entry.Port),
	)
	if entry.Method != "" {
		r.AddAttrs(slog.String("method", entry.Method))
	}
	if entry.Path != "" {
		r.AddAttrs(slog.String("path", entry.Path))
	}
	r.AddAttrs(slog.String("decision", string(entry.Decision)))
	if !entry.Enforced {
		r.AddAttrs(slog.Bool("monitor", true))
	}
	if entry.Intercepted {
		r.AddAttrs(slog.Bool("intercepted", true))
	}
	if entry.Reason != "" {
		r.AddAttrs(slog.String("reason", string(entry.Reason)))
	}
	r.AddAttrs(timingAttrs(entry)...)
	return r
}

// timingAttrs returns entry's set timings and, for a closed tunnel, what it carried.
func timingAttrs(entry Entry) []slog.Attr {
	var attrs []slog.Attr
	if entry.UpstreamConnectMillis > 0 {
		attrs = append(attrs, slog.Int64("upstream_connect_ms", entry.UpstreamConnectMillis))
	}
	if entry.DNSMillis > 0 {
		attrs = append(attrs, slog.Int64("dns_ms", entry.DNSMillis))
	}
	if entry.HandshakeMillis > 0 {
		attrs = append(attrs, slog.Int64("handshake_ms", entry.HandshakeMillis))
	}
	if entry.Event == EventClose {
		attrs = append(attrs, slog.Int64("duration_ms", entry.DurationMillis))
	}
	if entry.ClosedBy != "" {
		attrs = append(attrs,
			slog.Int64("bytes_sent", entry.BytesSent),
			slog.Int64("bytes_received", entry.BytesReceived),
			slog.String("closed_by", string(entry.ClosedBy)),
		)
	}
	return attrs
}

// httpErrorLog returns a std logger whose lines become slog errors, for net/http's ErrorLog.
func httpErrorLog() *log.Logger {
	return slog.NewLogLogger(slog.Default().Handler(), slog.LevelError)
}
