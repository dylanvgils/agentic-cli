// Package update resolves and rebuilds the tool images of `agentic update`.
package update

import (
	"github.com/dylanvgils/agentic-cli/internal/config/agentichome"
	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/config/precedence"
	"github.com/dylanvgils/agentic-cli/internal/image/layers"
	"github.com/dylanvgils/agentic-cli/internal/image/toolimage"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// Service resolves and rebuilds tool images for `agentic update`.
type Service struct {
	docker   Docker
	upstream Upstream
	tools    *tools.Registry
	layers   *layers.Set
	home     string // agentic data dir, for the custom installs store
}

// Target is one tool image to rebuild, with its resolved build options.
type Target struct {
	Tool  tools.Tool
	Image string
	Opts  toolimage.BuildOptions
	// Defined is the project's approved definition, saved once rebuilt
	Defined *agenticrc.Tool
}

// Plan is what Apply rebuilds.
type Plan struct {
	Targets []Target
	// Skipped is set when All skipped an image
	Skipped bool
}

// Scope describes which tools/images Resolve should target.
type Scope struct {
	// Tool is the tool to resolve in the namespace, or the one tool an All resolve narrows to (empty means every tool).
	Tool string
	// NamespaceFlag is --namespace; empty defers to the config
	NamespaceFlag string
	All           bool
}

// Request is the images to update, the build flags and the unapproved project.
type Request struct {
	Scope Scope
	Flags toolimage.BuildFlags
	// BaseSet and AptSet: a --base(-exact) or --apt(-exact) flag was given
	BaseSet bool
	AptSet  bool
	// PullExplicit is set by --pull, skipping the pull throttle
	PullExplicit bool
	Project      agenticrc.Project
}

// New returns a Service updating registry's tools, keeping custom installs under home.
func New(d Docker, u Upstream, registry *tools.Registry, set *layers.Set, home string) *Service {
	return &Service{
		docker:   d,
		upstream: u,
		tools:    registry,
		layers:   set,
		home:     home,
	}
}

// Resolve returns the plan for req's scope once approver approved changed build settings.
func (s *Service) Resolve(req Request, approver agentichome.SettingsApprover) (Plan, error) {
	if err := s.checkTool(req); err != nil {
		return Plan{}, err
	}

	approved, err := agentichome.CheckSettings(req.Project, s.home, agenticrc.PhaseBuild, approver)
	if err != nil {
		return Plan{}, err
	}

	rc := approved.Config()
	if err := s.tools.CheckAllRedefined(rc); err != nil {
		logging.Warnf("project tools skipped: %v", err)
	}

	namespace := precedence.Namespace(req.Scope.NamespaceFlag, rc)
	opts := toolimage.UpdateOptionsFor(req.Flags, req.BaseSet, req.AptSet, rc, s.layers)
	return s.resolveTargets(req, namespace, rc, opts)
}

// DryRun prints each target's Dockerfile, with its recovered options, instead of building it.
func (s *Service) DryRun(plan Plan) error {
	for _, t := range plan.Targets {
		content, err := toolimage.GenerateDockerfile(t.Tool, s.layers, t.Opts)
		if err != nil {
			return err
		}
		sandbox.PrintDryRunText(t.Tool.Name+" Dockerfile", content)
	}
	return nil
}

// Apply updates each target, then prunes; a failed target never stops the others.
func (s *Service) Apply(plan Plan) error {
	// Shared, so namespaces reuse layers
	cacheBust := docker.NewCacheBust()

	failures := logging.NewFailures("update", len(plan.Targets))
	for _, t := range plan.Targets {
		t.Opts.CacheBust = cacheBust

		if err := s.updateImage(t); err != nil {
			failures.Fail(t.Image, err)
			continue
		}

		if err := agentichome.RecordToolBuilt(s.home, t.Tool.Name, t.Defined); err != nil {
			logging.Warnf("could not record the build of %s: %v", t.Tool.Name, err)
		}
	}

	// Best effort: a failed cleanup never fails the update
	_, _ = s.docker.PruneImages()
	return failures.Err()
}
