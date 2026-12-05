package aqua

import (
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/infra/redact"
	"github.com/dylanvgils/agentic-cli/internal/infra/secretstore"
)

// Docker is the subset of *docker.Client this package uses.
type Docker interface {
	BuildAquaImage(opts tools.BuildOptions) error
	RunAqua(token redact.String, config string, command ...string) (string, error)
}

// Secrets returns a stored secret by name; secretstore.ErrNotFound when it isn't stored.
type Secrets interface {
	Get(name string) ([]byte, secretstore.Entry, error)
}
