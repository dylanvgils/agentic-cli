// Package build builds tool images for `agentic build`, printing generated Dockerfiles instead in dry-run mode.
package build

import (
	"errors"
	"fmt"
	"time"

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
	// All skips the Names it can't build, with a warning, instead of failing
	All bool
	// NamespaceFlag is --namespace; empty defers to the config
	NamespaceFlag string
	Flags         toolimage.BuildFlags
	Project       agenticrc.Project
}

// Target is one tool image to build.
type Target struct {
	Tool  tools.Tool
	Image string
	// Defined is a project tool's approved definition, saved once built; else nil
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
	names, err := s.resolveNames(req)
	if err != nil {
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

	namespace := precedence.Namespace(req.NamespaceFlag, rc)
	var targets []Target
	for _, name := range names {
		target, err := s.resolveTarget(name, namespace, rc)
		if req.All && errors.Is(err, agentichome.ErrNoStoredDefinition) {
			logging.Warnf("skipping %s: %v", name, err)
			continue
		}
		if err != nil {
			return Plan{}, err
		}
		targets = append(targets, target)
	}
	if len(targets) == 0 {
		return Plan{}, errors.New("no tool to build")
	}

	opts := toolimage.BuildOptionsFor(req.Flags, rc, s.layers)
	return Plan{Targets: targets, Opts: opts}, nil
}

// DryRun prints each target's Dockerfile instead of building it; labels go to stderr so stdout stays buildable.
func (s *Service) DryRun(plan Plan) error {
	for _, t := range plan.Targets {
		content, err := toolimage.GenerateDockerfile(t.Tool, s.layers, plan.Opts)
		if err != nil {
			return err
		}
		sandbox.PrintDryRunText(t.Tool.Name+" Dockerfile", content)
	}
	return nil
}

// Apply builds each target, then prunes; a failed target never stops the others.
func (s *Service) Apply(plan Plan) error {
	opts := plan.Opts

	if err := agentichome.SaveCustomInstalls(s.home, opts.CustomInstalls); err != nil {
		return fmt.Errorf("save custom installs: %w", err)
	}

	cfg, err := agentichome.LoadConfig(s.home)
	if err != nil {
		return err
	}

	// Shared, so tools reuse layers
	cacheBust := docker.NewCacheBust()

	failures := logging.NewFailures("build", len(plan.Targets))
	for _, t := range plan.Targets {
		logging.Step(t.Image)
		for _, line := range opts.Overrides() {
			logging.Detail(line)
		}

		targetOpts := s.withCacheKeys(opts, t, cacheBust, cfg.AptRefresh())
		if err := s.docker.BuildTool(t.Tool, t.Image, targetOpts); err != nil {
			failures.Fail(t.Image, err)
			continue
		}

		// A prune during the build may have removed them
		if err := agentichome.SaveCustomInstalls(s.home, opts.CustomInstalls); err != nil {
			logging.Warnf("could not store the custom installs of %s: %v", t.Image, err)
		}

		if err := agentichome.RecordToolBuilt(s.home, t.Tool.Name, t.Defined); err != nil {
			logging.Warnf("could not record the build of %s: %v", t.Tool.Name, err)
		}
	}

	// Best effort: a failed cleanup never fails the build
	_, _ = s.docker.PruneImages()
	return failures.Err()
}

// withCacheKeys returns opts with new cache keys, or those of an external cache or t's image.
func (s *Service) withCacheKeys(
	opts toolimage.BuildOptions, t Target, cacheBust string, aptInterval time.Duration,
) toolimage.BuildOptions {
	keyed := opts
	if len(opts.CacheFrom) > 0 || len(opts.CacheTo) > 0 {
		// Only keys every machine agrees on match an external cache
		keyed.AptRefresh = docker.SharedAptRefresh(aptInterval)
		return keyed
	}

	keyed.CacheBust = cacheBust
	keyed.AptRefresh = docker.NewAptRefresh()
	if opts.NoCache {
		return keyed
	}

	info, err := s.docker.InspectImage(t.Image)
	if err != nil || info == nil {
		return keyed
	}

	return s.withImageKeys(keyed, t.Tool, info, aptInterval)
}

// withImageKeys returns opts with the cache keys of info that still apply.
func (s *Service) withImageKeys(
	opts toolimage.BuildOptions, t tools.Tool, info *docker.ImageInfo, aptInterval time.Duration,
) toolimage.BuildOptions {
	keyed := opts
	keyed.AptRefresh = docker.AptRefresh(info.AptRefreshed, aptInterval)

	// With other inputs, the old key can match an older install
	sameInstalls := info.CustomInstallsHash == agentichome.CustomInstallsHash(opts.CustomInstalls)
	if sameInstalls && docker.SameInputs(info, t, s.layers, keyed) {
		keyed.CacheBust = info.CacheBust
	}

	return keyed
}

// resolveNames returns the allowed tools req builds, after checkDefinition on each.
func (s *Service) resolveNames(req Request) ([]string, error) {
	names, err := s.allowedNames(req)
	if err != nil {
		return nil, err
	}

	for _, name := range names {
		if err := s.checkDefinition(req, name); err != nil {
			return nil, err
		}
	}
	return names, nil
}

// checkDefinition refuses tool name when req's project defines it in a way that can't be built.
func (s *Service) checkDefinition(req Request, name string) error {
	// All builds the built-in tool instead of the project's
	if _, builtin := s.tools.Builtin(name); builtin && req.All {
		return nil
	}

	rc := req.Project.Config
	if err := s.tools.CheckRedefined(rc, name); err != nil {
		return err
	}
	return toolimage.CheckBases(s.layers, rc, name)
}

// allowedNames returns req's allowed tools; without All a disallowed one is an error.
func (s *Service) allowedNames(req Request) ([]string, error) {
	if req.All {
		return agentichome.AllowedTools(s.home, req.Project.Config, req.Names)
	}
	for _, name := range req.Names {
		if err := agentichome.CheckTool(s.home, req.Project, name); err != nil {
			return nil, err
		}
	}
	return req.Names, nil
}

// resolveTarget returns name's target from rc's definition, else the one its image records.
func (s *Service) resolveTarget(name, namespace string, rc *agenticrc.Config) (Target, error) {
	image, err := s.tools.ProjectImageName(rc, namespace, name)
	if err != nil {
		return Target{}, err
	}

	target := Target{Image: image}
	var ok bool
	if target.Tool, target.Defined, ok = s.tools.Defined(rc, name); ok {
		return target, nil
	}

	info, err := s.docker.InspectImage(image)
	if err != nil {
		return Target{}, err
	}
	target.Tool, err = docker.RecordedTool(name, info, s.home)
	return target, err
}
