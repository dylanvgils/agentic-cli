package aqua

import (
	"github.com/dylanvgils/agentic-cli/internal/image/sidecars"
	"github.com/dylanvgils/agentic-cli/internal/infra/redact"
)

// aquaSession runs aqua for one search or update, with its GitHub token.
type aquaSession struct {
	docker Docker
	token  redact.String
}

// startAqua builds the aqua image on registry's base and returns a session with the GitHub token.
func (s *Service) startAqua(registry string) (aquaSession, error) {
	if err := s.docker.BuildAquaImage(sidecars.BuildOptions{Registry: registry}); err != nil {
		return aquaSession{}, err
	}
	token := s.token.Value()
	return aquaSession{
		docker: s.docker,
		token:  token,
	}, nil
}
