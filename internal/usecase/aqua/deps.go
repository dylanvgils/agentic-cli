package aqua

import (
	"github.com/dylanvgils/agentic-cli/internal/image/toolimage"
	"github.com/dylanvgils/agentic-cli/internal/infra/redact"
)

// Docker is the subset of *docker.Client this package uses.
type Docker interface {
	BuildAquaImage(opts toolimage.BuildOptions) error
	RunAqua(token redact.String, config string, command ...string) (string, error)
}

// TokenSource yields the optional GitHub token.
type TokenSource interface {
	Value() redact.String
}
