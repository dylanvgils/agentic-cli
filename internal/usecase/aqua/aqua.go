// Package aqua searches the aqua registry and bumps the pinned [build] aqua_packages of each .agenticrc.toml.
package aqua

import (
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/infra/redact"
)

// Service runs aqua in a throwaway container to search packages and find updates.
type Service struct {
	docker Docker
	token  TokenSource
}

// aquaSession runs aqua for one search or update, with its GitHub token.
type aquaSession struct {
	docker Docker
	token  redact.String
}

// New returns a Service that runs aqua through d, with its GitHub token from token.
func New(d Docker, token TokenSource) *Service {
	return &Service{
		docker: d,
		token:  token,
	}
}

// startAqua builds the aqua image on registry's base and returns a session with the GitHub token.
func (s *Service) startAqua(registry string) (aquaSession, error) {
	if err := s.docker.BuildAquaImage(tools.BuildOptions{Registry: registry}); err != nil {
		return aquaSession{}, err
	}
	token := s.token.Value()
	return aquaSession{
		docker: s.docker,
		token:  token,
	}, nil
}
