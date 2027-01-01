package proxy

import (
	"bufio"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/dylanvgils/agentic-cli/internal/infra/urlmatch"
	"github.com/dylanvgils/agentic-cli/internal/network/certs"
)

const (
	// leafCommonName names every leaf; OpenSSL checks a hostname-like CN against the CA's DNS constraints, which reject an IP host's CN
	leafCommonName = "agentic proxy"
)

// injectPort is the only port intercepted for injection; other ports to a credentialed host tunnel untouched.
const injectPort = portHTTPS

// methodBlockedText is the body of a 405 for one of blockedMethods.
const methodBlockedText = "method not allowed by agentic proxy"

// blockedMethods are refused in an intercepted tunnel: TRACE/TRACK echo the secret, CONNECT would re-tunnel.
var blockedMethods = []string{http.MethodConnect, http.MethodTrace, "TRACK"}

// Injector terminates TLS for the tunnels the Server decrypts, putting credentialed hosts' secrets in the headers.
type Injector struct {
	ca        certs.CA
	creds     map[string]Credential // keyed by normalized exact host
	port      string                // the only port intercepted, injectPort outside tests
	transport http.RoundTripper

	mutex  sync.Mutex
	leaves map[string]*tls.Certificate // per host, issued on first use
}

// authWatch tracks a tunnel's auth failures and placeholders, per tunnel so git's anonymous first try doesn't count.
type authWatch struct {
	sawAuthFailure atomic.Bool
	sawPlaceholder atomic.Bool
}

// NewInjector builds an Injector holding creds and issuing leaves from ca.
func NewInjector(ca certs.CA, creds []Credential) *Injector {
	byHost := make(map[string]Credential)
	for _, cred := range creds {
		for _, host := range cred.Hosts {
			byHost[urlmatch.NormalizeHost(host)] = cred
		}
	}

	return &Injector{
		ca:     ca,
		creds:  byHost,
		port:   injectPort,
		leaves: make(map[string]*tls.Certificate),
		transport: &http.Transport{
			DialContext:         newGuardedDialer(blockedAddr).DialContext,
			TLSHandshakeTimeout: handshakeTimeout,
			IdleConnTimeout:     idleTimeout,
			MaxIdleConnsPerHost: maxIdleConnsPerHost,
			ForceAttemptHTTP2:   true,
			HTTP2: &http.HTTP2Config{
				SendPingTimeout: upstreamUserTimeout,
				PingTimeout:     pingTimeout,
			},
		},
	}
}

// credentialFor returns the credential for exactly host on the intercepted port; safe on a nil Injector.
func (i *Injector) credentialFor(host, port string) (Credential, bool) {
	if !i.intercepts(port) {
		return Credential{}, false
	}
	cred, ok := i.creds[urlmatch.NormalizeHost(host)]
	return cred, ok
}

// hostCredential returns host's credential on any port, if any; safe on a nil Injector.
func (i *Injector) hostCredential(host string) Credential {
	if i == nil {
		return Credential{}
	}

	return i.creds[urlmatch.NormalizeHost(host)]
}

// intercepts reports whether tunnels to port can be decrypted; safe on a nil Injector.
func (i *Injector) intercepts(port string) bool {
	return i != nil && port == i.port
}

// leaf returns the cached server cert for host, already normalized by the caller, issuing it on first use.
func (i *Injector) leaf(host string) (*tls.Certificate, error) {
	i.mutex.Lock()
	defer i.mutex.Unlock()

	if cert, ok := i.leaves[host]; ok {
		return cert, nil
	}

	pair, err := i.ca.IssueLeaf(leafCommonName, x509.ExtKeyUsageServerAuth, []string{host})
	if err != nil {
		return nil, fmt.Errorf("issue leaf for %s: %w", host, err)
	}
	cert := pair.TLSCertificate()
	i.leaves[host] = &cert
	return &cert, nil
}

// handshake hijacks the CONNECT and completes TLS as host, answering a fixed 500 if it fails before the hijack.
func (i *Injector) handshake(w http.ResponseWriter, host string) (*tls.Conn, error) {
	leaf, err := i.leaf(host)
	if err != nil {
		http.Error(w, proxyFailedText, http.StatusInternalServerError)
		return nil, err
	}

	client, err := hijack(w)
	if err != nil {
		http.Error(w, proxyFailedText, http.StatusInternalServerError)
		return nil, err
	}

	if _, err := io.WriteString(client, connectEstablished); err != nil {
		_ = client.Close()
		return nil, err
	}

	return serveTLS(client, leaf, host)
}

// serve answers requests on the client's TLS conn with handler until it closes.
func (i *Injector) serve(tlsConn *tls.Conn, handler http.Handler) {
	conn, err := awaitFirstByte(tlsConn, idleTimeout)
	if err != nil {
		return
	}

	server := newHTTPServer(handler)
	server.Protocols = interceptProtocols()
	listener := newOneConnListener(conn)
	_ = server.Serve(listener)
}

// reverseProxy forwards to host:port with cred's secret swapped in; onResponse sees each response before the scrub.
func (i *Injector) reverseProxy(host, port string, cred Credential, scrub *strings.Replacer, onResponse func(*http.Response)) *httputil.ReverseProxy {
	// JoinHostPort brackets IPv6; the default port is then dropped to keep the Host header clean
	hostPort := net.JoinHostPort(host, port)
	target := &url.URL{
		Scheme: "https",
		Host:   strings.TrimSuffix(hostPort, ":443"),
	}

	return &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(target)
			substitute(pr.Out.Header, cred)
		},
		ModifyResponse: func(resp *http.Response) error {
			onResponse(resp)
			scrubHeader(resp.Header, scrub)
			return nil
		},
		Transport:     i.transport,
		FlushInterval: -1, // stream SSE
		ErrorLog:      httpErrorLog(),
	}
}

// intercept terminates the CONNECT's TLS and serves its requests with cred, checking their paths.
func (s *Server) intercept(w http.ResponseWriter, entry Entry, cred Credential) {
	start := time.Now()
	tlsConn, entry, ok := s.startIntercept(w, entry)
	if !ok {
		return
	}
	defer func() { _ = tlsConn.Close() }()

	entry.Intercepted = true
	logged := s.logBehind(entry)

	watch := &authWatch{}
	handler := s.interceptHandler(entry, cred, watch)
	s.inject.serve(tlsConn, handler)

	<-logged
	s.logEnd(entry, cred, watch, start)
}

// startIntercept completes the client's TLS handshake, returning entry with its time and logging a failure.
func (s *Server) startIntercept(w http.ResponseWriter, entry Entry) (*tls.Conn, Entry, bool) {
	start := time.Now()
	tlsConn, err := s.inject.handshake(w, entry.Host)
	entry.HandshakeMillis = time.Since(start).Milliseconds()

	if clientClosed(err) {
		s.logClientClosed(entry, err)
		return nil, entry, false
	}
	if err != nil {
		s.logger.Log(entry.failed(ReasonProxyFailed, err))
		return nil, entry, false
	}

	return tlsConn, entry, true
}

// interceptHandler checks and forwards a tunnel's decrypted requests.
func (s *Server) interceptHandler(entry Entry, cred Credential, watch *authWatch) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if methodBlocked(r.Method) {
			http.Error(w, methodBlockedText, http.StatusMethodNotAllowed)
			return
		}

		if !s.passPath(w, entry, r.URL) {
			return
		}

		if cred.PullOnly && !s.passPull(w, entry, r) {
			return
		}

		if !s.passForeign(w, entry, cred, r) {
			return
		}

		// An upgraded connection would skip the path and pull checks
		if cred.PullOnly || s.allow.pathRestricted(entry.Host) {
			dropUpgrade(r.Header)
		}

		s.forwardIntercepted(w, r, entry, cred, watch)
	})
}

// forwardIntercepted sends r with cred swapped in and scrubs it back out of the response.
func (s *Server) forwardIntercepted(
	w http.ResponseWriter,
	r *http.Request,
	entry Entry,
	cred Credential,
	watch *authWatch,
) {
	first := watch.request(r.Header, cred)
	if first && cred.Registry {
		// Logged now, as the proxy can be killed before the tunnel closes
		s.logLogin(entry)
	}

	// Per request, as the Basic forms to scrub depend on what this request sent
	scrub := newScrubber(r.Header, cred)
	reverse := s.inject.reverseProxy(entry.Host, entry.Port, cred, scrub, watch.response)
	reverse.ErrorHandler = s.interceptFailed(entry)

	ctx := s.upstreamContext(r, entry.Host)
	out := r.WithContext(ctx)
	reverse.ServeHTTP(&scrubWriter{ResponseWriter: w, scrub: scrub}, out)

	// Trailers land in w's header after the body and are sent once the handler returns
	scrubHeader(w.Header(), scrub)
}

// logLogin logs that entry's tunnel sent its registry login.
func (s *Server) logLogin(entry Entry) {
	entry.Event = EventLogin
	s.logger.Log(entry)
}

// logEnd logs a missed placeholder, then the tunnel's closing entry.
func (s *Server) logEnd(entry Entry, cred Credential, watch *authWatch, start time.Time) {
	if watch.missedPlaceholder(cred) {
		entry.Reason = missedReason(cred)
		s.logger.Log(entry)
	}

	s.logger.Log(entry.closed(start))
}

// interceptFailed returns the reverse proxy's error handler for entry's tunnel.
func (s *Server) interceptFailed(entry Entry) func(http.ResponseWriter, *http.Request, error) {
	return func(w http.ResponseWriter, r *http.Request, err error) {
		// The client cancelled or hung up, so there's no one left to answer
		if r.Context().Err() != nil {
			s.logClientClosed(entry, err)
			return
		}

		s.refuseUpstream(w, entry, err)
	}
}

// request reports whether this is the tunnel's first request with cred's placeholder.
func (a *authWatch) request(header http.Header, cred Credential) (first bool) {
	return hasPlaceholder(header, cred) && a.sawPlaceholder.CompareAndSwap(false, true)
}

// response notes an upstream 401 or 403.
func (a *authWatch) response(resp *http.Response) {
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		a.sawAuthFailure.Store(true)
	}
}

// missedPlaceholder reports an auth failure on a credential tunnel that never sent the placeholder.
func (a *authWatch) missedPlaceholder(cred Credential) bool {
	return len(cred.Headers) > 0 && a.sawAuthFailure.Load() && !a.sawPlaceholder.Load()
}

// missedReason returns the log reason for a missed placeholder.
func missedReason(cred Credential) Reason {
	if cred.Registry {
		return ReasonNoLogin
	}

	return ReasonNoPlaceholder
}

// serveTLS completes the client's TLS handshake on client as host with leaf, closing client if it fails.
func serveTLS(client net.Conn, leaf *tls.Certificate, host string) (*tls.Conn, error) {
	tlsConn := tls.Server(client, &tls.Config{
		Certificates: []tls.Certificate{*leaf},
		NextProtos:   []string{"h2", "http/1.1"}, // h2 multiplexes a client's concurrent requests on one tunnel
		MinVersion:   tls.VersionTLS13,
	})

	_ = client.SetDeadline(time.Now().Add(handshakeTimeout))
	if err := tlsConn.Handshake(); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("client handshake for %s: %w", host, err)
	}
	_ = client.SetDeadline(time.Time{})
	return tlsConn, nil
}

// interceptProtocols serves HTTP/1.1 and h2 on a decrypted conn; net/http sees it wrapped, not as TLS, so h2 is its unencrypted form.
func interceptProtocols() *http.Protocols {
	var protocols http.Protocols
	protocols.SetHTTP1(true)
	protocols.SetUnencryptedHTTP2(true)
	return &protocols
}

// awaitFirstByte waits for conn's first byte, so a pre-opened tunnel gets the idle timeout, not the header timeout.
func awaitFirstByte(conn net.Conn, timeout time.Duration) (net.Conn, error) {
	reader := bufio.NewReader(conn)
	_ = conn.SetReadDeadline(time.Now().Add(timeout))
	_, err := reader.Peek(1)
	_ = conn.SetReadDeadline(time.Time{})
	if err != nil {
		return nil, fmt.Errorf("await first request: %w", err)
	}
	return &bufferedConn{Conn: conn, reader: reader}, nil
}

// methodBlocked matches blockedMethods in any case, as some upstreams ignore it.
func methodBlocked(method string) bool {
	return slices.ContainsFunc(blockedMethods, func(blocked string) bool {
		return strings.EqualFold(blocked, method)
	})
}
