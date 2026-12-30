package update

import (
	"github.com/dylanvgils/agentic-cli/internal/config/agentichome"
	"github.com/dylanvgils/agentic-cli/internal/image/toolimage"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/infra/version"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
)

// Docker is the subset of *docker.Client this package uses.
type Docker interface {
	ListAllImages(filters ...docker.ImageFilter) ([]*docker.ImageInfo, error)
	InspectImage(name string) (*docker.ImageInfo, error)
	BuildTool(t tools.Tool, image string, opts toolimage.BuildOptions) error
	PullBase(image, base string) (bool, error)
	PruneImages() (string, error)
}

// Upstream reads a tool's latest released version.
type Upstream interface {
	Latest(src version.Source) (string, error)
}

// Preloader copies built images into the other runtimes that need their own copy.
type Preloader interface {
	Preload(images []string)
}

// Prompter offers a tool update and approves the build settings its rebuild uses.
type Prompter interface {
	agentichome.SettingsApprover
	OfferToolUpdate(tool, installed, latest string) bool
}
