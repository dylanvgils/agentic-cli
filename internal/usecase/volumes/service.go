// Package volumes lists and removes agentic's named volumes across every runtime.
package volumes

// Service manages agentic's named volumes in every runtime.
type Service struct {
	docker Docker
	others []Runtime // runtimes besides Docker, listed best-effort
}

// New returns a Service over Docker volumes and those of the other installed runtimes.
func New(d Docker, others ...Runtime) *Service {
	return &Service{docker: d, others: others}
}
