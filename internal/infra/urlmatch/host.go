// Package urlmatch normalizes hosts and validates and matches URL path patterns for allowlists.
package urlmatch

import (
	"slices"
	"strings"
)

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
