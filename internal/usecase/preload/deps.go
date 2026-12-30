package preload

import (
	"github.com/dylanvgils/agentic-cli/internal/runtime/microsandbox"
)

// Microsandbox is the subset of *microsandbox.Client this package uses.
type Microsandbox interface {
	Available() error
	EnsureImage(src microsandbox.ImageSource, image string) (ref string, err error)
}
