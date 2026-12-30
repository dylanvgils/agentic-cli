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

// checkPull refuses requests to a pull-only host other than pulls, and drops upgrades.
func (s *Server) checkPull(next http.Handler, entry Entry) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.passPull(w, entry, r) {
			return
		}

		dropUpgrade(r.Header)
		next.ServeHTTP(w, r)
	})
}

// passPull reports whether r to a pull-only host may go on, which only a read may.
func (s *Server) passPull(w http.ResponseWriter, entry Entry, r *http.Request) bool {
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		return true
	}

	entry.Method = r.Method
	entry.Path = r.URL.EscapedPath()
	return s.passNonPull(w, entry)
}

// passNonPull logs a pull-only refusal and answers 405, or lets it pass in monitor mode.
func (s *Server) passNonPull(w http.ResponseWriter, entry Entry) bool {
	blocked := entry.refused(ReasonPullOnly, s.monitor)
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
