// Package update resolves and rebuilds the tool images of `agentic update`.
package update

import (
	"github.com/dylanvgils/agentic-cli/internal/image/layers"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
)

// Service resolves and rebuilds tool images for `agentic update`.
type Service struct {
	docker   Docker
	upstream Upstream
	tools    *tools.Registry
	layers   *layers.Set
	home     string // agentic data dir, for the custom installs store
}

// New returns a Service updating registry's tools, keeping custom installs under home.
func New(d Docker, u Upstream, registry *tools.Registry, set *layers.Set, home string) *Service {
	return &Service{
		docker:   d,
		upstream: u,
		tools:    registry,
		layers:   set,
		home:     home,
	}
}
