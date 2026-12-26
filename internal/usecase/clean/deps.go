package clean

import "github.com/dylanvgils/agentic-cli/internal/runtime/docker"

// ImageCleaner removes a runtime's own copies of the tool images; clean calls it on every runtime.
type ImageCleaner interface {
	CleanImage(image string) error
}

// ActiveRuns tells which tools and images have an active run on any runtime.
type ActiveRuns interface {
	RunningTools() (map[string]bool, error)
	RunningImages() (map[string]bool, error)
}

// Docker is the subset of *docker.Client this package uses.
type Docker interface {
	ImageCleaner

	ListAllImages(filters ...docker.ImageFilter) ([]*docker.ImageInfo, error)
	CleanBaseImages() error
	SweepRuns(toolHome string) (docker.SweptRuns, error)
	PruneImages() (string, error)
	PruneBuildCache() (string, error)
	RemoveNetwork() error
}
