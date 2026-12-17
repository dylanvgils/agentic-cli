// Package urlmatch normalizes hosts and validates and matches URL path patterns for allowlists.
package urlmatch

import (
	"net"
	"regexp"
	"slices"
	"strings"
)

// maxHostLen is the longest DNS name accepted as an exact host.
const maxHostLen = 253

// validLabel is a DNS label: up to 63 letters, digits and inner hyphens.
var validLabel = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?$`)

// NormalizeHost lower-cases host and drops a trailing root dot.
func NormalizeHost(host string) string {
	host = strings.TrimSuffix(host, ".")
	return strings.ToLower(host)
}

// NormalizeHosts returns hosts normalized, without duplicates, in first-seen order.
func NormalizeHosts(hosts []string) []string {
	var normalized []string
	for _, host := range hosts {
		host = NormalizeHost(host)
		if !slices.Contains(normalized, host) {
			normalized = append(normalized, host)
		}
	}
	return normalized
}

// ValidHost reports whether host is an IP or a DNS name of letters, digits and inner hyphens.
func ValidHost(host string) bool {
	if net.ParseIP(host) != nil {
		return true
	}
	if len(host) > maxHostLen {
		return false
	}
	for label := range strings.SplitSeq(host, ".") {
		if !validLabel.MatchString(label) {
			return false
		}
	}
	return true
}

// ValidHostEntry reports whether entry, once normalized, is an allowlist entry: a ValidHost, .example.com or *.example.com.
func ValidHostEntry(entry string) bool {
	host := NormalizeHost(entry)
	if suffix, ok := WildcardSuffix(host); ok {
		host = suffix[1:]
	}
	return ValidHost(host)
}

// WildcardSuffix returns the normalized ".example.com" suffix for a wildcard entry, or ok=false for an exact entry.
func WildcardSuffix(entry string) (string, bool) {
	if after, ok := strings.CutPrefix(entry, "*."); ok {
		return "." + after, true
	}
	if strings.HasPrefix(entry, ".") {
		return entry, true
	}
	return "", false
}
