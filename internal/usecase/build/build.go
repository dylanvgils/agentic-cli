// Package build builds tool images for `agentic build`, printing generated Dockerfiles instead in dry-run mode.
package build

import (
	"fmt"
	"time"

	"github.com/dylanvgils/agentic-cli/internal/config/agentichome"
	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/config/precedence"
	"github.com/dylanvgils/agentic-cli/internal/image/layers"
	"github.com/dylanvgils/agentic-cli/internal/image/toolimage"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// Service builds tool images for `agentic build`.
type Service struct {
	docker Docker
	tools  *tools.Registry
	layers *layers.Set
	home   string // agentic data dir, for the custom installs store and update check timestamps
}

// Request is the tools to build, the build flags and the unapproved project.
type Request struct {
	Names []string
	// NamespaceFlag is --namespace; empty defers to the config
	NamespaceFlag string
	Flags         toolimage.BuildFlags
	Project       agenticrc.Project
}

// Target is one tool image to build.
type Target struct {
	Name  string
	Image string
	// Defined is the project's approved definition of the tool, saved once built; nil for any other tool
	Defined *agenticrc.Tool
}

// Plan is what Apply builds, with options shared by every target.
type Plan struct {
	Targets []Target
	Opts    toolimage.BuildOptions
}

// New returns a Service building registry's tools, keeping custom installs under home.
func New(d Docker, registry *tools.Registry, set *layers.Set, home string) *Service {
	return &Service{
		docker: d,
		tools:  registry,
		layers: set,
		home:   home,
	}
}

// Resolve returns the plan to build req's tools once approver approved changed build settings.
func (s *Service) Resolve(req Request, approver agentichome.SettingsApprover) (Plan, error) {
	approved, err := agentichome.CheckSettings(req.Project, s.home, agenticrc.PhaseBuild, approver)
	if err != nil {
		return Plan{}, err
	}

	rc := approved.Config()
	if err := s.tools.SetFromConfig(rc.Tools...); err != nil {
		return Plan{}, err
	}

	namespace := precedence.Namespace(req.NamespaceFlag, rc)
	targets := make([]Target, len(req.Names))
	for i, name := range req.Names {
		image, err := s.tools.ImageName(namespace, name)
		if err != nil {
			return Plan{}, err
		}
		targets[i] = Target{Name: name, Image: image}
		if defined, ok := rc.Tool(name); ok {
			targets[i].Defined = &defined
		}
	}

	opts := toolimage.BuildOptionsFor(req.Flags, rc, s.layers)
	return Plan{Targets: targets, Opts: opts}, nil
}

// DryRun prints each target's Dockerfile instead of building it; labels go to stderr so stdout stays buildable.
func (s *Service) DryRun(plan Plan) error {
	for _, t := range plan.Targets {
		toolConfig, ok := s.tools.Get(t.Name)
		if !ok {
			return fmt.Errorf("unknown tool %q", t.Name)
		}

		content, err := toolimage.GenerateDockerfile(toolConfig, s.layers, plan.Opts)
		if err != nil {
			return err
		}
		sandbox.PrintDryRunText(t.Name+" Dockerfile", content)
	}
	return nil
}

// Apply builds each target, then prunes what the builds left behind; a build resets `agentic run`'s update check.
func (s *Service) Apply(plan Plan) error {
	opts := plan.Opts
	if err := agentichome.SaveCustomInstalls(s.home, opts.CustomInstalls); err != nil {
		return fmt.Errorf("saving custom installs: %w", err)
	}

	for _, t := range plan.Targets {
		logging.Step(t.Image)
		for _, line := range opts.Overrides() {
			logging.Detail(line)
		}

		if err := s.docker.BuildTool(t.Name, t.Image, opts); err != nil {
			return err
		}
		s.saveDefined(t)

		state, err := agentichome.LoadState(s.home)
		if err == nil {
			err = state.MarkToolChecked(t.Name, time.Now(), s.home)
		}
		if err != nil {
			logging.Warnf("could not record update check for %s: %v", t.Name, err)
		}
	}

	// Best effort: a failed cleanup never fails the build
	_, _ = s.docker.PruneImages()
	return nil
}

// saveDefined remembers t's project definition, so later commands know the tool from any directory.
func (s *Service) saveDefined(t Target) {
	if t.Defined == nil {
		return
	}
	if err := agentichome.SaveCustomTool(s.home, *t.Defined); err != nil {
		logging.Warnf("could not remember %s: %v", t.Name, err)
	}
}
