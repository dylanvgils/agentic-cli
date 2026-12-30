package proxy

import (
	"net/http"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/infra/urlmatch"
)

const (
	// pullOnlyText is the body of a 405 for a request that isn't a pull.
	pullOnlyText = "only pulls are allowed by agentic proxy"

	// pullMethods is the Allow header of that 405.
	pullMethods = "GET, HEAD"

	// registryAPIPrefix starts every registry API path, and some token service paths.
	registryAPIPrefix = "/v2/"

	// uploadsPath is in the path of every POST of a push.
	uploadsPath = "/blobs/uploads"
)

// pullOnly reports whether host's credential may only pull; safe on a nil Injector.
func (i *Injector) pullOnly(host string) bool {
	if i == nil {
		return false
	}

	return i.creds[urlmatch.NormalizeHost(host)].PullOnly
}

// checkPull refuses requests other than pulls and drops upgrades on pull-only hosts.
func (s *Server) checkPull(next http.Handler, entry Entry) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.passPull(w, entry, r) {
			return
		}

		if s.inject.pullOnly(entry.Host) {
			dropUpgrade(r.Header)
		}
		next.ServeHTTP(w, r)
	})
}

// passPull refuses r on a pull-only host unless it is a read.
func (s *Server) passPull(w http.ResponseWriter, entry Entry, r *http.Request) bool {
	isRead := r.Method == http.MethodGet || r.Method == http.MethodHead
	if isRead || !s.inject.pullOnly(entry.Host) {
		return true
	}

	blocked := entry.refused(ReasonPullOnly, s.monitor)
	blocked.Method = r.Method
	blocked.Path = r.URL.EscapedPath()
	return s.passNonPull(w, blocked)
}

// passTunnelPull refuses a plain tunnel to a pull-only host, as it hides the requests.
func (s *Server) passTunnelPull(w http.ResponseWriter, entry Entry) bool {
	if !s.inject.pullOnly(entry.Host) {
		return true
	}

	blocked := entry.refused(ReasonPullOnly, s.monitor)
	return s.passNonPull(w, blocked)
}

// passNonPull logs a pull-only refusal and answers 405, or lets it pass in monitor mode.
func (s *Server) passNonPull(w http.ResponseWriter, blocked Entry) bool {
	s.logger.Log(blocked)
	if !blocked.Enforced {
		return true
	}

	w.Header().Set("Allow", pullMethods)
	http.Error(w, pullOnlyText, http.StatusMethodNotAllowed)
	return false
}

// refusedPush reports whether e is a refused push or delete, not docker's login POST.
func (e Entry) refusedPush() bool {
	if e.Reason != ReasonPullOnly {
		return false
	}

	isTunnel := e.Path == ""
	if isTunnel {
		return true
	}

	isLogin := e.Method == http.MethodPost && !strings.Contains(e.Path, uploadsPath)
	return strings.HasPrefix(e.Path, registryAPIPrefix) && !isLogin
}
