package proxy

import (
	"net/http"
	"net/url"
	"slices"
	"strings"
)

// pathBlockedText is the body of a 403 for a path no rule of its host allows.
const pathBlockedText = "path not allowed by agentic proxy allowlist"

// unsafePathParts may decode or split differently upstream than in the rule check (lowercased escaped path).
var unsafePathParts = []string{"%2f", "%5c", "%2e", "%25", "%3b", "\\", ";"}

// checkPaths refuses paths entry's host rules don't allow and drops upgrades on path rule hosts.
func (s *Server) checkPaths(next http.Handler, entry Entry) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.passPath(w, entry, r.URL) {
			return
		}
		if s.allow.pathRestricted(entry.Host) {
			dropUpgrade(r.Header)
		}
		next.ServeHTTP(w, r)
	})
}

// passPath reports whether a request to u may go on, refusing a path no rule allows.
func (s *Server) passPath(w http.ResponseWriter, entry Entry, u *url.URL) bool {
	if !s.allow.pathRestricted(entry.Host) {
		return true
	}

	path, safe := requestPath(u)
	if safe && s.allow.AllowsPath(entry.Host, path) {
		return true
	}

	entry.Path = u.EscapedPath()
	s.blockPath(w, entry)
	return s.monitor
}

// passTunnelPath refuses a plain tunnel to a path rule host, as it hides the path.
func (s *Server) passTunnelPath(w http.ResponseWriter, entry Entry) bool {
	if !s.allow.pathRestricted(entry.Host) {
		return true
	}

	s.blockPath(w, entry)
	return s.monitor
}

// blockPath logs entry as path-blocked and answers 403; monitor mode only logs it.
func (s *Server) blockPath(w http.ResponseWriter, entry Entry) {
	blocked := s.refusedUnlessMonitor(entry, ReasonPathBlocked)
	s.logger.Log(blocked)

	if blocked.Enforced {
		http.Error(w, pathBlockedText, http.StatusForbidden)
	}
}

// requestPath returns u's decoded path ("/" when empty), or ok=false for one an upstream may read differently.
func requestPath(u *url.URL) (string, bool) {
	if u.Opaque != "" {
		return "", false
	}

	escaped := strings.ToLower(u.EscapedPath())
	if escaped == "" {
		return "/", true
	}
	if !strings.HasPrefix(escaped, "/") {
		return "", false
	}
	if slices.ContainsFunc(unsafePathParts, func(part string) bool { return strings.Contains(escaped, part) }) {
		return "", false
	}

	unprintable := func(r rune) bool { return r < ' ' || r > '~' }
	if strings.ContainsFunc(u.Path, unprintable) {
		return "", false
	}

	for segment := range strings.SplitSeq(u.Path, "/") {
		if strings.HasSuffix(segment, ".") || strings.HasSuffix(segment, " ") {
			return "", false
		}
	}
	return u.Path, true
}

// dropUpgrade removes non-WebSocket upgrades, whose connections would skip the path check.
func dropUpgrade(h http.Header) {
	upgrade := strings.TrimSpace(h.Get("Upgrade"))
	if strings.EqualFold(upgrade, "websocket") {
		return
	}
	h.Del("Upgrade")
	h.Del("HTTP2-Settings")
}
