// Package textutil holds small string helpers.
package textutil

// Truncate cuts s to n bytes and marks the cut with "...".
func Truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
