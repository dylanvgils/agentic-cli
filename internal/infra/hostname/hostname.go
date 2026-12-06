// Package hostname normalizes hostnames so equivalent spellings compare equal.
package hostname

import (
	"slices"
	"strings"
)

// Normalize lower-cases host and drops a trailing root dot.
func Normalize(host string) string {
	host = strings.TrimSuffix(host, ".")
	return strings.ToLower(host)
}

// NormalizeAll returns hosts normalized, without duplicates, in first-seen order.
func NormalizeAll(hosts []string) []string {
	var normalized []string
	for _, host := range hosts {
		host = Normalize(host)
		if !slices.Contains(normalized, host) {
			normalized = append(normalized, host)
		}
	}
	return normalized
}
