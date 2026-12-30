package build

import (
	"github.com/dylanvgils/agentic-cli/internal/image/toolimage"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
)

// Docker is the subset of *docker.Client this package uses.
type Docker interface {
	PullImage(image string) error
	InspectImage(name string) (*docker.ImageInfo, error)
	BuildTool(t tools.Tool, image string, opts toolimage.BuildOptions) error
	PruneImages() (string, error)
}

// Preloader copies built images into the other runtimes that need their own copy.
type Preloader interface {
	Preload(images []string)
}
