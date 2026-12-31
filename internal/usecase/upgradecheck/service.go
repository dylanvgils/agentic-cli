// Package upgradecheck checks for and offers to apply a newer agentic CLI release from PersistentPreRunE, as update.Offer does per tool.
package upgradecheck

import "github.com/dylanvgils/agentic-cli/internal/infra/buildinfo"

// Service checks for and applies newer agentic releases.
type Service struct {
	releases Releases
	version  string // the installed agentic version
}

// New returns a Service that upgrades this build and fetches releases through r.
func New(r Releases) *Service {
	return &Service{
		releases: r,
		version:  buildinfo.Version,
	}
}
