package proxy

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/textproto"
	"slices"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/infra/hostname"
)

// hostDeniedText answers a host the allowlist doesn't allow.
const hostDeniedText = "host not allowed by agentic proxy allowlist"

// hopHeaders are per-connection (RFC 9110 7.6.1), so the proxy never forwards them.
var hopHeaders = []string{
	"Connection",
	"Proxy-Connection",
	"Keep-Alive",
	"Proxy-Authenticate",
	"Proxy-Authorization",
	"Te",
	"Trailer",
	"Transfer-Encoding",
	"Upgrade",
}

// flushWriter flushes each write, so streamed responses (SSE) aren't held back.
type flushWriter struct {
	w http.ResponseWriter
}

// Server is a forward proxy for allowlisted hosts that logs every attempt; monitor mode logs without blocking.
type Server struct {
	allow    *Allowlist
	logger   *Logger
	monitor  bool
	inject   *Injector // nil disables credential injection
	upstream upstream
}

// Write writes p and flushes it.
func (f flushWriter) Write(p []byte) (int, error) {
	n, err := f.w.Write(p)
	if err != nil {
		return n, err
	}
	return n, http.NewResponseController(f.w).Flush()
}

// NewServer builds a Server enforcing allow unless monitor; a nil inject disables injection.
func NewServer(allow *Allowlist, logger *Logger, monitor bool, inject *Injector) *Server {
	return &Server{allow: allow, logger: logger, monitor: monitor, inject: inject, upstream: newUpstream(blockedAddr)}
}

// ServeHTTP handles both CONNECT (HTTPS tunnels) and plain HTTP forwarding.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodConnect {
		s.handleConnect(w, r)
		return
	}
	s.handleHTTP(w, r)
}

// handleConnect checks a CONNECT and intercepts or tunnels it.
func (s *Server) handleConnect(w http.ResponseWriter, r *http.Request) {
	host, port := splitHostPort(r.Host)
	host = hostname.Normalize(host)

	entry, forward := s.verdict(ProtocolHTTPS, host, port)
	if !forward {
		s.answer(w, entry, http.StatusForbidden, hostDeniedText)
		return
	}

	// intercept logs once the client handshake succeeds
	if cred, ok := s.decrypt(host, port); ok {
		s.intercept(w, entry, cred)
		return
	}

	if !s.passTunnelPath(w, entry) {
		return
	}
	s.tunnel(w, r, entry)
}

// handleHTTP checks a plain HTTP request and forwards it.
func (s *Server) handleHTTP(w http.ResponseWriter, r *http.Request) {
	host, port := splitHostPort(r.Host)
	host = hostname.Normalize(host)
	if port == "" {
		port = defaultPort(r.URL.Scheme)
	}

	entry, forward := s.verdict(ProtocolHTTP, host, port)
	if !forward {
		s.answer(w, entry, http.StatusForbidden, hostDeniedText)
		return
	}

	if !s.passPath(w, entry, r.URL) {
		return
	}

	s.forward(w, r, entry)
}

// forward sends r to entry's host and copies the response back.
func (s *Server) forward(w http.ResponseWriter, r *http.Request, entry Entry) {
	r.RequestURI = ""
	removeHopHeaders(r.Header)
	resp, err := s.upstream.transport.RoundTrip(r.WithContext(s.upstreamContext(r, entry.Host)))
	if err != nil {
		s.refuseUpstream(w, entry, err)
		return
	}
	defer func() { _ = resp.Body.Close() }()

	s.logger.Log(entry)
	copyResponse(w, resp)
}

// verdict returns the unlogged access entry and whether to forward; monitor mode always forwards.
func (s *Server) verdict(protocol Protocol, host, port string) (Entry, bool) {
	allowed := s.allow.Allows(host, port)

	decision := DecisionDeny
	if allowed {
		decision = DecisionAllow
	}

	entry := Entry{
		Protocol: protocol,
		Host:     host,
		Port:     port,
		Decision: decision,
		Enforced: !s.monitor,
	}
	return entry, allowed || s.monitor
}

// upstreamContext returns r's context, letting the dial reach private addresses only for an exact allowlist host.
func (s *Server) upstreamContext(r *http.Request, host string) context.Context {
	return withPrivateOK(r.Context(), s.allow.exactMatch(host))
}

// decrypt reports whether to terminate host's tunnel, with its credential if any; matches DecryptedHosts.
func (s *Server) decrypt(host, port string) (Credential, bool) {
	if cred, ok := s.inject.credentialFor(host, port); ok {
		return cred, true
	}
	return Credential{}, s.inject.intercepts(port) && s.allow.pathRestricted(host)
}

// answer logs entry and answers the client with code and a fixed text, never an error that may name internal addresses.
func (s *Server) answer(w http.ResponseWriter, entry Entry, code int, text string) {
	s.logger.Log(entry)
	http.Error(w, text, code)
}

// refuseUpstream answers a failed upstream dial or request: 403 for a blocked address, which monitor mode also enforces,
// else 502.
func (s *Server) refuseUpstream(w http.ResponseWriter, entry Entry, err error) {
	if errors.Is(err, errBlockedAddr) {
		s.answer(w, entry.refused(ReasonBlockedAddr, false), http.StatusForbidden, errBlockedAddr.Error())
		return
	}
	s.answer(w, entry.failed(ReasonUpstreamFailed, err), http.StatusBadGateway, "upstream unreachable via agentic proxy")
}

// logBehind logs entry without holding up its connection, as concurrent tunnels queue on the log; the channel closes once it's written.
func (s *Server) logBehind(entry Entry) <-chan struct{} {
	logged := make(chan struct{})
	go func() {
		s.logger.Log(entry)
		close(logged)
	}()
	return logged
}

// logClientClosed logs entry as closed by the client with err.
func (s *Server) logClientClosed(entry Entry, err error) {
	s.logger.Log(entry.failed(ReasonClientClosed, err))
}

// copyResponse writes resp's status, end-to-end headers and body to w.
func copyResponse(w http.ResponseWriter, resp *http.Response) {
	removeHopHeaders(resp.Header)
	for key, values := range resp.Header {
		for _, v := range values {
			w.Header().Add(key, v)
		}
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(flushWriter{w}, resp.Body)
}

// removeHopHeaders drops hop-by-hop headers, including the ones Connection names.
func removeHopHeaders(h http.Header) {
	listed := strings.Split(strings.Join(h.Values("Connection"), ","), ",")
	for _, name := range slices.Concat(hopHeaders, listed) {
		h.Del(textproto.TrimString(name))
	}
}

// defaultPort returns the port for a URL without one: 443 for https, else 80.
func defaultPort(scheme string) string {
	if strings.EqualFold(scheme, "https") {
		return portHTTPS
	}
	return portHTTP
}

// splitHostPort separates "host:port", returning an empty port when none is present.
func splitHostPort(hostport string) (host, port string) {
	host, port, err := net.SplitHostPort(hostport)
	if err != nil {
		return hostport, ""
	}
	return host, port
}

// newHTTPServer returns a server for client connections, with header and idle timeouts so a client can't hold one open.
func newHTTPServer(handler http.Handler) *http.Server {
	return &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: handshakeTimeout,
		IdleTimeout:       idleTimeout,
		ErrorLog:          httpErrorLog(),
	}
}
