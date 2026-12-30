// Package preload copies built tool images into microsandbox, so their first VM start doesn't have to.
package preload

import (
	"github.com/dylanvgils/agentic-cli/internal/config/agentichome"
	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
	"github.com/dylanvgils/agentic-cli/internal/runtime/microsandbox"
)

// Service copies tool images into microsandbox.
type Service struct {
	source       microsandbox.ImageSource
	microsandbox Microsandbox
	home         string // agentic data dir, for the preload setting
}

// New returns a Service copying images from src into m when home's agentic.json asks for it.
func New(src microsandbox.ImageSource, m Microsandbox, home string) *Service {
	return &Service{
		source:       src,
		microsandbox: m,
		home:         home,
	}
}

// Preload copies images into msb if enabled; it only warns, as a run copies a missing image itself.
func (s *Service) Preload(images []string) {
	if len(images) == 0 {
		return
	}

	cfg, err := agentichome.LoadConfig(s.home)
	if err != nil {
		logging.Warnf("images not preloaded into microsandbox: %v", err)
		return
	}
	if !cfg.PreloadMicrosandbox {
		return
	}

	if err := s.microsandbox.Available(); err != nil {
		logging.Warnf("images not preloaded into microsandbox: %v", err)
		return
	}

	for _, image := range images {
		if _, err := s.microsandbox.EnsureImage(s.source, image); err != nil {
			logging.Warnf("%s not preloaded into microsandbox: %v", image, err)
		}
	}
}
