package update

import (
	"maps"
	"slices"
	"time"

	"github.com/dylanvgils/agentic-cli/internal/config/agentichome"
	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/image/toolimage"
	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
)

// autoPullInterval is the minimum time between automatic pulls or base checks of an image.
const autoPullInterval = 24 * time.Hour

// checkTool refuses a named tool that isn't allowed or whose project definition can't be built.
func (s *Service) checkTool(req Request) error {
	scope := req.Scope
	if scope.All {
		return nil
	}
	if err := agentichome.CheckTool(s.home, req.Project, scope.Tool); err != nil {
		return err
	}

	rc := req.Project.Config
	if err := s.tools.CheckRedefined(rc, scope.Tool); err != nil {
		return err
	}
	return toolimage.CheckBases(s.layers, rc, scope.Tool)
}

// resolveTargets returns the plan for every image (All) or the tool's image in namespace.
func (s *Service) resolveTargets(
	req Request, namespace string, rc *agenticrc.Config, opts toolimage.BuildOptions,
) (Plan, error) {
	if req.Scope.All {
		return s.resolveAll(req.Scope.Tool, opts, req.PullExplicit)
	}

	target, err := s.resolveTool(req.Scope.Tool, namespace, rc, opts, req.PullExplicit)
	if err != nil {
		return Plan{}, err
	}
	return Plan{Targets: []Target{target}}, nil
}

// resolveAll returns the plan for every allowed image with a known definition.
func (s *Service) resolveAll(filterTool string, opts toolimage.BuildOptions, pullExplicit bool) (Plan, error) {
	cfg, err := agentichome.LoadConfig(s.home)
	if err != nil {
		return Plan{}, err
	}

	images, err := s.listImages(filterTool)
	if err != nil {
		return Plan{}, err
	}

	var plan Plan
	disallowed := make(map[string]bool)
	for _, info := range images {
		if !info.IsToolImage() {
			continue
		}

		if !cfg.AllowedTools.Allows(info.Tool) {
			disallowed[info.Tool] = true
			continue
		}

		// Empty config: the image can be another project's
		target, err := s.target(info.Tool, info.Image, info, &agenticrc.Config{})
		if err != nil {
			logging.Warnf("skipping %s: %v", info.Image, err)
			plan.Skipped = true
			continue
		}

		recovered := recoverOpts(s.home, info, opts)
		target.Opts = s.applyPullThrottle(recovered, info, pullExplicit)
		plan.Targets = append(plan.Targets, target)
	}

	if len(disallowed) > 0 {
		s.warnDisallowed(disallowed)
		plan.Skipped = true
	}

	return plan, nil
}

// listImages returns every image, or only filterTool's when set.
func (s *Service) listImages(filterTool string) ([]*docker.ImageInfo, error) {
	if filterTool == "" {
		return s.docker.ListAllImages()
	}

	return s.docker.ListAllImages(docker.ToolFilter(filterTool))
}

// warnDisallowed warns about each skipped tool that allowed_tools leaves out.
func (s *Service) warnDisallowed(disallowed map[string]bool) {
	configFile := agentichome.ConfigFile(s.home)
	for _, tool := range slices.Sorted(maps.Keys(disallowed)) {
		logging.Warnf("skipping %s: not in allowed_tools of %s", tool, configFile)
	}
}

// resolveTool returns name's target in namespace, recovering its build options when the image is built.
func (s *Service) resolveTool(
	name, namespace string, rc *agenticrc.Config, opts toolimage.BuildOptions, pullExplicit bool,
) (Target, error) {
	image, err := s.tools.ProjectImageName(rc, namespace, name)
	if err != nil {
		return Target{}, err
	}

	info, err := s.docker.InspectImage(image)
	if err != nil {
		return Target{}, err
	}

	target, err := s.target(name, image, info, rc)
	if err != nil {
		return Target{}, err
	}

	recovered := opts
	if info != nil {
		recovered = recoverOpts(s.home, info, opts)
	}

	target.Opts = s.applyPullThrottle(recovered, info, pullExplicit)
	return target, nil
}

// target returns image's target without options, preferring rc's definition.
func (s *Service) target(name, image string, info *docker.ImageInfo, rc *agenticrc.Config) (Target, error) {
	target := Target{Image: image}
	var ok bool
	if target.Tool, target.Defined, ok = s.tools.Defined(rc, name); ok {
		return target, nil
	}

	var err error
	target.Tool, err = docker.RecordedTool(name, info, s.home)
	return target, err
}

// applyPullThrottle drops an automatic pull soon after the last pull or base check.
func (s *Service) applyPullThrottle(
	opts toolimage.BuildOptions, info *docker.ImageInfo, pullExplicit bool,
) toolimage.BuildOptions {
	if pullExplicit || info == nil {
		return opts
	}

	throttled := opts
	if docker.IsFresh(info.Pulled, autoPullInterval) || s.baseCheckedRecently(info.Image) {
		throttled.Pull = false
	}

	return throttled
}

// baseCheckedRecently reports whether image's base was checked within autoPullInterval.
func (s *Service) baseCheckedRecently(image string) bool {
	state, err := agentichome.LoadState(s.home)
	if err != nil {
		return false
	}

	return time.Since(state.LastBaseCheck[image]) < autoPullInterval
}
