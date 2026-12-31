// Package clean removes agentic's images and shared Docker resources for `agentic clean` and `agentic prune`.
package clean

import "github.com/dylanvgils/agentic-cli/internal/image/tools"

// Service removes agentic-owned images from every runtime and shared Docker resources.
type Service struct {
	docker   Docker
	tools    *tools.Registry
	runs     ActiveRuns
	runtimes []ImageCleaner // other runtimes holding copies of the tool images, cleaned best-effort
	home     string         // agentic data dir, for the custom installs store and sidecar state
}

// New returns a Service cleaning agentic state under home and registry's tool images from every runtime.
func New(home string, d Docker, registry *tools.Registry, runs ActiveRuns, runtimes ...ImageCleaner) *Service {
	return &Service{
		docker:   d,
		tools:    registry,
		runs:     runs,
		runtimes: runtimes,
		home:     home,
	}
}
