// Package build builds tool images for `agentic build`, printing generated Dockerfiles instead in dry-run mode.
package build

import (
	"github.com/dylanvgils/agentic-cli/internal/image/layers"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
)

// Service builds tool images for `agentic build`.
type Service struct {
	docker Docker
	tools  *tools.Registry
	layers *layers.Set
	home   string // agentic data dir, for the custom installs store and update check timestamps
}

// New returns a Service building registry's tools, keeping custom installs under home.
func New(d Docker, registry *tools.Registry, set *layers.Set, home string) *Service {
	return &Service{
		docker: d,
		tools:  registry,
		layers: set,
		home:   home,
	}
}
