// Package sidecar builds the proxy and DinD sidecar images and decides when they need a refresh.
package sidecar

// Service builds and refreshes the sidecar images.
type Service struct {
	docker Docker
}

// New returns a Service that talks to Docker through d.
func New(d Docker) *Service {
	return &Service{docker: d}
}
