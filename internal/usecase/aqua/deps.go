package aqua

import (
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
)

// Docker is the subset of *docker.Client this package uses.
type Docker interface {
	BuildAquaImage(image string, opts tools.BuildOptions) error
	AquaUpdate(image, config string) (updated, log string, err error)
	AquaList(image, config string) (string, error)
	AquaDescribe(image, config string, packages []string) (string, error)
}
