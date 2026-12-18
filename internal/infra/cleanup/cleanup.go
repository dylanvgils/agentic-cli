// Package cleanup returns deferred cleanup errors without masking an earlier one.
package cleanup

// Capture runs fn and sets *err to its error, unless *err is already set.
func Capture(err *error, fn func() error) {
	if ferr := fn(); ferr != nil && *err == nil {
		*err = ferr
	}
}
