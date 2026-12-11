package sidecar

import (
	"github.com/dylanvgils/agentic-cli/internal/image/toolimage"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
)

// Docker is the subset of *docker.Client this package uses.
type Docker interface {
	InspectImage(name string) (*docker.ImageInfo, error)
	BuildProxyImage(image, version, sourceDir string, opts toolimage.BuildOptions) error
	BuildDindImage(image string, opts toolimage.BuildOptions) error
	PruneImages() (string, error)
}
