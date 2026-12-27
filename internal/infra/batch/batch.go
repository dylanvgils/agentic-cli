// Package batch lets an action on several targets carry on after a failure.
package batch

import (
	"fmt"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
)

// Batch collects the failed targets of one action.
type Batch struct {
	action string
	size   int
	failed []string
	err    error // the last failure
}

// New returns a Batch for action on size targets.
func New(action string, size int) *Batch {
	return &Batch{
		action: action,
		size:   size,
	}
}

// Fail records that target name failed, warning unless it's the only target.
func (b *Batch) Fail(name string, err error) {
	b.failed = append(b.failed, name)
	b.err = err
	if b.size > 1 {
		logging.Warnf("%s: %v", name, err)
	}
}

// Err returns an error naming the failed targets, a lone target's own error, or nil.
func (b *Batch) Err() error {
	if len(b.failed) == 0 || b.size == 1 {
		return b.err
	}

	names := strings.Join(b.failed, ", ")
	return fmt.Errorf("%s failed for %s", b.action, names)
}
