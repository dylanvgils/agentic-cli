package build

import (
	"github.com/dylanvgils/agentic-cli/internal/image/tool"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
)

// Docker is the subset of *docker.Client this package uses.
type Docker interface {
	BuildTool(t tool.Tool, image string, opts tools.BuildOptions) error
	PruneImages() (string, error)
}
