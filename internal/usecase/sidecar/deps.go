package sidecar

import (
	"github.com/dylanvgils/agentic-cli/internal/image/sidecars"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
)

// Docker is the subset of *docker.Client this package uses.
type Docker interface {
	InspectImage(name string) (*docker.ImageInfo, error)
	BuildProxyImage(image, version, sourceDir string, opts sidecars.BuildOptions) error
	BuildDindImage(image string, opts sidecars.BuildOptions) error
	PruneImages() (string, error)
}
