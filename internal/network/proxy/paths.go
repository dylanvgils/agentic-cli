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

// passPath reports whether a request to u may go on; monitor mode logs a refused path on its own line first.
func (s *Server) passPath(w http.ResponseWriter, entry Entry, u *url.URL) bool {
	blocked, ok := s.pathVerdict(entry, u)
	return ok || s.passBlocked(w, blocked)
}

// passTunnelPath refuses a plain tunnel to a path rule host, as it hides the path; monitor mode only logs it.
func (s *Server) passTunnelPath(w http.ResponseWriter, entry Entry) bool {
	if !s.allow.pathRestricted(entry.Host) {
		return true
	}
	blocked := s.markPathBlocked(entry)
	return s.passBlocked(w, blocked)
}

// passBlocked refuses a path-blocked entry, or only logs it in monitor mode and lets it pass.
func (s *Server) passBlocked(w http.ResponseWriter, blocked Entry) bool {
	if blocked.Enforced {
		s.refusePath(w, blocked)
		return false
	}
	s.logger.Log(blocked)
	return true
}

// refusePath logs entry and answers 403 for a path its host's rules don't allow.
func (s *Server) refusePath(w http.ResponseWriter, entry Entry) {
	s.logger.Log(entry)
	http.Error(w, pathBlockedText, http.StatusForbidden)
}

// pathVerdict reports whether u's path is allowed on entry's host, else returns entry marked path-blocked.
func (s *Server) pathVerdict(entry Entry, u *url.URL) (Entry, bool) {
	if !s.allow.pathRestricted(entry.Host) {
		return entry, true
	}

	path, safe := requestPath(u)
	if safe && s.allow.AllowsPath(entry.Host, path) {
		return entry, true
	}

	entry = s.markPathBlocked(entry)
	entry.Path = u.EscapedPath()
	return entry, false
}

// markPathBlocked returns entry denied for its path, enforced unless in monitor mode.
func (s *Server) markPathBlocked(entry Entry) Entry {
	return entry.refused(ReasonPathBlocked, s.monitor)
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
