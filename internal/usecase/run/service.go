// Package run builds the sandbox.RunSpec for `agentic run`, syncing marketplaces and assembling resolved volumes, env vars, and resource limits.
package run

import (
	"github.com/dylanvgils/agentic-cli/internal/image/marketplace"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/infra/git"
	"github.com/dylanvgils/agentic-cli/internal/network/credentials"
)

// Service builds RunSpecs and run-time instructions for `agentic run`.
type Service struct {
	docker       Docker
	microsandbox Microsandbox
	tools        *tools.Registry
	// syncMarketplaces clones or updates marketplaces with git; tests swap it so they need no network
	syncMarketplaces func(entries []marketplace.Entry, dirFor func(marketplace.Entry) string) ([]marketplace.Result, error)
	toolUpdates      ToolUpdates
	sidecarImages    SidecarImages
	watchdog         Watchdog
	commandLog       CommandLog
	secrets          credentials.Store
}

// New returns a Service running with deps.
func New(deps Deps) *Service {
	return &Service{
		docker:           deps.Docker,
		microsandbox:     deps.Microsandbox,
		tools:            deps.Tools,
		syncMarketplaces: marketplace.NewSyncer(git.New()).Sync,
		toolUpdates:      deps.ToolUpdates,
		sidecarImages:    deps.SidecarImages,
		watchdog:         deps.Watchdog,
		commandLog:       deps.CommandLog,
		secrets:          deps.Secrets,
	}
}
