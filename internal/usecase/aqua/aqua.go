// Package aqua searches the aqua registry and bumps the pinned [build] aqua_packages of each .agenticrc.toml.
package aqua

import (
	"errors"
	"os"

	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
	"github.com/dylanvgils/agentic-cli/internal/infra/redact"
	"github.com/dylanvgils/agentic-cli/internal/infra/secretstore"
	"github.com/dylanvgils/agentic-cli/internal/network/credentials"
)

// tokenSpec is the secret aqua uses as its GitHub token.
const tokenSpec = "store:aqua"

// Service runs aqua in a throwaway container to search packages and find updates.
type Service struct {
	docker  Docker
	secrets Secrets
}

// aquaSession runs aqua for one search or update, with its GitHub token.
type aquaSession struct {
	docker Docker
	token  redact.String
}

// New returns a Service that runs aqua through d, with its GitHub token from secrets.
func New(d Docker, secrets Secrets) *Service {
	return &Service{
		docker:  d,
		secrets: secrets,
	}
}

// startAqua builds the aqua image on registry's base and returns a session with the GitHub token.
func (s *Service) startAqua(registry string) (aquaSession, error) {
	if err := s.docker.BuildAquaImage(tools.BuildOptions{Registry: registry}); err != nil {
		return aquaSession{}, err
	}
	token, err := s.githubToken()
	if err != nil {
		return aquaSession{}, err
	}
	return aquaSession{docker: s.docker, token: token}, nil
}

// githubToken returns the host's GITHUB_TOKEN, else the stored aqua secret, else empty.
func (s *Service) githubToken() (redact.String, error) {
	if token := os.Getenv(tools.AquaTokenEnv); token != "" {
		return redact.String(token), nil
	}

	secret, err := credentials.ResolveSecret(tokenSpec, s.secrets)
	if errors.Is(err, secretstore.ErrNotFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if secret.Notice != "" {
		logging.Warn(secret.Notice)
	}
	return secret.Value, nil
}
