// Package watch reaps a run once its agentic process exits.
package watch

import "time"

// teardownTimeout bounds the teardown, so a hung runtime can't keep the watchdog alive forever.
const teardownTimeout = 2 * time.Minute

// reapGrace lets runtime calls in flight at the kill finish, as they can still create a resource.
const reapGrace = 5 * time.Second

// Service waits for a run's agentic process to exit, then reaps the run.
type Service struct {
	runs            Runs
	teardownTimeout time.Duration
	reapGrace       time.Duration
}

// New returns a Service tearing runs down through runs.
func New(runs Runs) *Service {
	return &Service{
		runs:            runs,
		teardownTimeout: teardownTimeout,
		reapGrace:       reapGrace,
	}
}
