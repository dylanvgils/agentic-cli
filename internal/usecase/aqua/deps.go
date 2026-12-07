package aqua

import (
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/infra/redact"
)

// Docker is the subset of *docker.Client this package uses.
type Docker interface {
	BuildAquaImage(opts tools.BuildOptions) error
	RunAqua(token redact.String, config string, command ...string) (string, error)
}

// TokenSource yields the optional GitHub token; github.Token reads it.
type TokenSource interface {
	Value() redact.String
}
