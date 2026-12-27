package logging

import (
	"fmt"
	"strings"
)

// Failures collects the failed targets of one action, so it can carry on with the others.
type Failures struct {
	action string
	size   int
	failed []string
	err    error // the last failure
}

// NewFailures returns the Failures of action on size targets.
func NewFailures(action string, size int) *Failures {
	return &Failures{
		action: action,
		size:   size,
	}
}

// Fail records that target name failed, warning unless it's the only target.
func (f *Failures) Fail(name string, err error) {
	f.failed = append(f.failed, name)
	f.err = err
	if f.size > 1 {
		Warnf("%s: %v", name, err)
	}
}

// Err returns an error naming the failed targets, a lone target's own error, or nil.
func (f *Failures) Err() error {
	if len(f.failed) == 0 || f.size == 1 {
		return f.err
	}

	names := strings.Join(f.failed, ", ")
	return fmt.Errorf("%s failed for %s", f.action, names)
}
