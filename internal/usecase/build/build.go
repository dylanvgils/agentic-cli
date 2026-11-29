// Package build builds tool images for `agentic build`, printing generated Dockerfiles instead in dry-run mode.
package build

import (
	"fmt"
	"time"

	"github.com/dylanvgils/agentic-cli/internal/config/agentichome"
	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// Service builds tool images for `agentic build`.
type Service struct {
	docker Docker
	home   string // agentic data dir, for the custom installs store and update check timestamps
}

// Request is the tools to build, their options and the config files they came from.
type Request struct {
	Names     []string
	Namespace string
	Opts      tools.BuildOptions
	Layers    []agenticrc.Layer
}

// Target is one tool image to build.
type Target struct {
	Name  string
	Image string
}

// Plan is what Apply builds, with options shared by every target.
type Plan struct {
	Targets []Target
	Opts    tools.BuildOptions
}

// New returns a Service that talks to Docker through d and keeps custom installs under home.
func New(d Docker, home string) *Service {
	return &Service{docker: d, home: home}
}

// Resolve returns the plan to build req's tools once prompter approved changed build settings.
func (s *Service) Resolve(req Request, prompter Prompter) (Plan, error) {
	targets := make([]Target, len(req.Names))
	for i, name := range req.Names {
		image, err := tools.ImageName(name, req.Namespace)
		if err != nil {
			return Plan{}, err
		}
		targets[i] = Target{Name: name, Image: image}
	}

	if err := agentichome.CheckSettings(req.Layers, s.home, agenticrc.PhaseBuild, prompter.ApproveSettings); err != nil {
		return Plan{}, err
	}
	return Plan{Targets: targets, Opts: req.Opts}, nil
}

// DryRun prints each target's Dockerfile instead of building it; labels go to stderr so stdout stays buildable.
func (s *Service) DryRun(plan Plan) error {
	for _, t := range plan.Targets {
		content, err := tools.GenerateDockerfile(t.Name, plan.Opts)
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
