package clean

import "github.com/dylanvgils/agentic-cli/internal/runtime/docker"

// ImageCleaner removes a runtime's own copies of the tool images; clean calls it on every runtime.
type ImageCleaner interface {
	CleanImage(image string) error
}

// RunningTools tells which tools have an active run on any runtime, so their data stays.
type RunningTools interface {
	RunningTools() map[string]bool
}

// Docker is the subset of *docker.Client this package uses.
type Docker interface {
	ImageCleaner

	ListAllImages(filters ...docker.ImageFilter) ([]*docker.ImageInfo, error)
	ListRunningContainers() ([]*docker.ContainerInfo, error)
	CleanBaseImages() error
	SweepRuns(toolHome string) (docker.SweptRuns, error)
	PruneImages() (string, error)
	PruneBuildCache() (string, error)
	RemoveNetwork() error
}
