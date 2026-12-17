// Package proxy is a fail-closed forward proxy that limits a run to allowed hosts and logs every attempt.
package proxy

import (
	"slices"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/infra/urlmatch"
)

// DefaultPorts are the only destination ports the proxy allows.
var DefaultPorts = []string{portHTTP, portHTTPS}

// Allowlist matches hosts exactly or, with a leading "." or "*.", a domain and its subdomains; never by substring.
type Allowlist struct {
	exact    map[string]bool
	suffixes []string            // normalized to ".example.com", matches the domain and subdomains
	paths    map[string][]string // path patterns per exact host, limiting it even where another rule matches it
}

// NewAllowlist builds an Allowlist from rules; a host's path rules win over rules allowing it whole.
func NewAllowlist(rules []Rule) *Allowlist {
	allowList := &Allowlist{exact: make(map[string]bool), paths: make(map[string][]string)}

	for _, rule := range rules {
		trimmed := strings.TrimSpace(rule.Host)
		entry := urlmatch.NormalizeHost(trimmed)
		if entry == "" {
			continue
		}

		if len(rule.Paths) > 0 {
			allowList.paths[entry] = append(allowList.paths[entry], rule.Paths...)
			continue
		}

		if suffix, ok := urlmatch.WildcardSuffix(entry); ok {
			if !slices.Contains(allowList.suffixes, suffix) {
				allowList.suffixes = append(allowList.suffixes, suffix)
			}
			continue
		}

		allowList.exact[entry] = true
	}

	return allowList
}

// Allows reports whether host on port is allowed: a default port and a matching or path rule host.
func (a *Allowlist) Allows(host, port string) bool {
	if !slices.Contains(DefaultPorts, port) {
		return false
	}
	return a.matchesHost(host) || a.pathRestricted(host)
}

// AllowsPath reports whether path is allowed on host; always true for a host without path rules.
func (a *Allowlist) AllowsPath(host, path string) bool {
	patterns, restricted := a.paths[urlmatch.NormalizeHost(host)]
	if !restricted {
		return true
	}
	return slices.ContainsFunc(patterns, func(pattern string) bool { return urlmatch.MatchPath(pattern, path) })
}

// matchesHost reports whether host matches an entry, ignoring the port.
func (a *Allowlist) matchesHost(host string) bool {
	host = urlmatch.NormalizeHost(host)
	if a.exact[host] {
		return true
	}

	for _, suffix := range a.suffixes {
		// suffix is ".example.com"; match the bare domain and any subdomain.
		if host == suffix[1:] || strings.HasSuffix(host, suffix) {
			return true
		}
	}

	return false
}

// exactMatch reports whether host matches an exact entry or path rule, which may then resolve to a private address.
func (a *Allowlist) exactMatch(host string) bool {
	return a.exact[urlmatch.NormalizeHost(host)] || a.pathRestricted(host)
}

// pathRestricted reports whether host is allowed only on the paths of its rules.
func (a *Allowlist) pathRestricted(host string) bool {
	return len(a.paths[urlmatch.NormalizeHost(host)]) > 0
}
