package build

import (
	"github.com/dylanvgils/agentic-cli/internal/image/toolimage"
)

// Docker is the subset of *docker.Client this package uses.
type Docker interface {
	BuildTool(tool, image string, opts toolimage.BuildOptions) error
	PruneImages() (string, error)
}
