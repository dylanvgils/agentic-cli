// Package aqua searches the aqua registry and bumps the pinned [build] aqua_packages of each .agenticrc.toml.
package aqua

import (
	"errors"
	"os"

	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/infra/secretstore"
)

// tokenSecret is the stored secret aqua uses as its GitHub token.
const tokenSecret = "aqua"

// Service runs aqua in a throwaway container to search packages and find updates.
type Service struct {
	docker  Docker
	secrets Secrets
}

// New returns a Service that runs aqua through d, with its GitHub token from secrets.
func New(d Docker, secrets Secrets) *Service {
	return &Service{
		docker:  d,
		secrets: secrets,
	}
}

// githubToken returns the host's GITHUB_TOKEN, else the stored aqua secret, else empty.
func (s *Service) githubToken() (string, error) {
	if token := os.Getenv(tools.AquaTokenEnv); token != "" {
		return token, nil
	}

	value, entry, err := s.secrets.Get(tokenSecret)
	if errors.Is(err, secretstore.ErrNotFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	entry.WarnExpiry()
	return string(value), nil
}
