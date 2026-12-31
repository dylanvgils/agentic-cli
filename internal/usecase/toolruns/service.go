// Package toolruns reads what agentic's tools have on every runtime, without running anything: running tools and their images.
package toolruns

// Service lists the tools running in Docker containers and microsandbox VMs, and their images.
type Service struct {
	docker Docker
	msb    Microsandbox
}

// New returns a Service listing tools on Docker and microsandbox.
func New(d Docker, msb Microsandbox) *Service {
	return &Service{
		docker: d,
		msb:    msb,
	}
}
