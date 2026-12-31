// Package aqua searches the aqua registry and bumps the pinned [build] aqua_packages of each .agenticrc.toml.
package aqua

// Service runs aqua in a throwaway container to search packages and find updates.
type Service struct {
	docker Docker
	token  TokenSource
}

// New returns a Service that runs aqua through d with token.
func New(d Docker, token TokenSource) *Service {
	return &Service{
		docker: d,
		token:  token,
	}
}
