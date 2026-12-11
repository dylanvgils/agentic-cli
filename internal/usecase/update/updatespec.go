// Package update resolves and applies `agentic update` targets: which tool images to rebuild, with which recovered build options, and whether to throttle an automatic --pull.
package update

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/dylanvgils/agentic-cli/internal/config/agentichome"
	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/config/precedence"
	"github.com/dylanvgils/agentic-cli/internal/image/tool"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// autoPullInterval bounds how often an automatic --pull may hit the registry again for the same image.
const autoPullInterval = 24 * time.Hour

// Service resolves and rebuilds tool images for `agentic update`.
type Service struct {
	docker   Docker
	upstream Upstream
	registry *tool.Registry
	home     string // agentic data dir, for the custom installs store
}

// Target is one tool image to rebuild, with its resolved build options.
type Target struct {
	Tool  tool.Tool
	Image string
	Opts  tools.BuildOptions
}

// Plan is what Apply rebuilds.
type Plan struct {
	Targets []Target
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
	Flags tools.BuildFlags
	// BaseSet and AptSet: a --base(-exact) or --apt(-exact) flag was given
	BaseSet bool
	AptSet  bool
	// PullExplicit is set by --pull, skipping the pull throttle
	PullExplicit bool
	Project      agenticrc.Project
}

// New returns a Service that talks to Docker through d, looks up the latest versions of registry's tools through u and
// keeps custom installs under home.
func New(d Docker, u Upstream, registry *tool.Registry, home string) *Service {
	return &Service{
		docker:   d,
		upstream: u,
		registry: registry,
		home:     home,
	}
}

// Resolve returns the plan for req's scope once approver approved changed build settings.
func (s *Service) Resolve(req Request, approver agentichome.SettingsApprover) (Plan, error) {
	approved, err := agentichome.CheckSettings(req.Project, s.home, agenticrc.PhaseBuild, approver)
	if err != nil {
		return Plan{}, err
	}

	rc := approved.Config()
	namespace := precedence.Namespace(req.Scope.NamespaceFlag, rc)
	opts := tools.UpdateOptionsFor(req.Flags, req.BaseSet, req.AptSet, rc)
	targets, err := s.resolveTargets(req, namespace, opts)
	if err != nil {
		return Plan{}, err
	}
	return Plan{Targets: targets}, nil
}

// DryRun prints each target's Dockerfile, with its recovered options, instead of building it.
func (s *Service) DryRun(plan Plan) error {
	for _, t := range plan.Targets {
		content, err := tools.GenerateDockerfile(t.Tool, t.Opts)
		if err != nil {
			return err
		}
		sandbox.PrintDryRunText(t.Tool.Name+" Dockerfile", content)
	}
	return nil
}

// Apply rebuilds each target, stopping at the first failure, then prunes; one shared cache bust lets namespaces reuse
// layers, and each update resets `agentic run`'s update check.
func (s *Service) Apply(plan Plan) error {
	cacheBust := docker.NewCacheBust()
	for _, t := range plan.Targets {
		t.Opts.CacheBust = cacheBust
		if err := s.apply(t.Tool, t.Image, t.Opts); err != nil {
			return err
		}

		name := t.Tool.Name
		state, err := agentichome.LoadState(s.home)
		if err == nil {
			err = state.MarkToolChecked(name, time.Now(), s.home)
		}
		if err != nil {
			logging.Warnf("could not record update check for %s: %v", name, err)
		}
	}

	// Best effort: a failed cleanup never fails the update
	_, _ = s.docker.PruneImages()
	return nil
}

// resolveTargets returns every image (All) or the tool's image in namespace.
func (s *Service) resolveTargets(req Request, namespace string, opts tools.BuildOptions) ([]Target, error) {
	if req.Scope.All {
		return s.resolveAll(req.Scope.Tool, opts, req.PullExplicit)
	}

	target, err := s.resolveTool(req.Scope.Tool, namespace, opts, req.PullExplicit)
	if err != nil {
		return nil, err
	}
	return []Target{target}, nil
}

// apply rebuilds image for t, reporting base/apt/version before the build starts.
func (s *Service) apply(t tool.Tool, image string, opts tools.BuildOptions) error {
	logging.Step(image)
	for _, line := range opts.Overrides() {
		logging.Detail(line)
	}

	info, err := s.docker.InspectImage(image)
	if err != nil {
		info = nil
	}

	upToDate := false
	if info != nil {
		latest, newer, ok := s.upstream.LatestToolVersion(t, info.Version)
		reportBeforeUpdate(info.Version, latest, newer, ok)
		upToDate = ok && !newer
	}

	return s.rebuild(t, image, info, upToDate, opts)
}

func (s *Service) resolveAll(filterTool string, opts tools.BuildOptions, pullExplicit bool) ([]Target, error) {
	var filters []docker.ImageFilter
	if filterTool != "" {
		filters = append(filters, docker.ToolFilter(filterTool))
	}

	images, err := s.docker.ListAllImages(filters...)
	if err != nil {
		return nil, err
	}

	var targets []Target
	for _, info := range images {
		t, ok := s.registry.Get(info.Tool)
		if !ok {
			continue
		}
		recovered := recoverOpts(s.home, info, opts)
		toolOpts := applyPullThrottle(recovered, info, pullExplicit)
		targets = append(targets, Target{
			Tool:  t,
			Image: info.Image,
			Opts:  toolOpts,
		})
	}
	return targets, nil
}

// resolveTool returns name's target in namespace, recovering its build options when the image is built.
func (s *Service) resolveTool(name, namespace string, opts tools.BuildOptions, pullExplicit bool) (Target, error) {
	image, err := s.registry.ImageName(name, namespace)
	if err != nil {
		return Target{}, err
	}
	t, _ := s.registry.Get(name)

	info, err := s.docker.InspectImage(image)
	if err != nil {
		return Target{}, err
	}

	toolOpts := opts
	if info != nil {
		toolOpts = recoverOpts(s.home, info, opts)
	}
	toolOpts = applyPullThrottle(toolOpts, info, pullExplicit)

	return Target{
		Tool:  t,
		Image: image,
		Opts:  toolOpts,
	}, nil
}

// rebuild restamps an up-to-date image, or rebuilds it with base/version/apt recovered from info's labels.
func (s *Service) rebuild(t tool.Tool, image string, info *docker.ImageInfo, upToDate bool, opts tools.BuildOptions) error {
	opts.VerifyApt = len(opts.AptPackages) > 0

	if info != nil {
		if !opts.NoCache && !opts.Pull && upToDate {
			s.docker.RestampImage(image, *info)
			return nil
		}
		opts = recoverRebuildOpts(info, opts)
	}
	opts.CacheBust = rebuildCacheBust(opts, info, upToDate)

	if err := agentichome.SaveCustomInstalls(s.home, opts.CustomInstalls); err != nil {
		return fmt.Errorf("saving custom installs: %w", err)
	}

	return s.docker.BuildTool(t, image, opts)
}

// recoverRebuildOpts fills opts with the base, versions and apt packages info was built with; it verifies apt only when
// the user's packages add to the recovered ones.
func recoverRebuildOpts(info *docker.ImageInfo, opts tools.BuildOptions) tools.BuildOptions {
	userPkgs := opts.AptPackages
	opts.BaseOverride = docker.RecoveredBaseOverride(info, opts)

	if info.VersionArgs != "" {
		recovered := docker.RecoverVersionArgs(info.VersionArgs)
		opts.Versions = mergeVersions(recovered, opts.Versions)
	}

	var recoveredPkgs []string
	opts.AptPackages, recoveredPkgs = docker.RecoveredAptPackages(info, opts)
	if recoveredPkgs != nil {
		opts.VerifyApt = len(userPkgs) > 0 && hasNewAptPackages(userPkgs, recoveredPkgs)
	}
	return opts
}

// rebuildCacheBust returns the cache bust of a rebuild: info's when the image is up to date and the cache is kept, so
// Docker's cache doesn't fall back to a stale unrelated build, else opts' or a new one.
func rebuildCacheBust(opts tools.BuildOptions, info *docker.ImageInfo, upToDate bool) string {
	if !opts.NoCache && upToDate {
		if info != nil {
			return info.CacheBust
		}
		return opts.CacheBust
	}
	if opts.CacheBust == "" {
		return docker.NewCacheBust()
	}
	return opts.CacheBust
}

// applyPullThrottle leaves opts.Pull untouched if --pull was explicit or there's no image to check; otherwise it disables auto-pull if agentic.pulled shows a pull within autoPullInterval.
func applyPullThrottle(opts tools.BuildOptions, info *docker.ImageInfo, pullExplicit bool) tools.BuildOptions {
	if pullExplicit || info == nil {
		return opts
	}

	if docker.PullIsFresh(info.Pulled, autoPullInterval) {
		opts.Pull = false
	}

	return opts
}

// recoverOpts fills opts from what info was built with; opts.CustomInstalls (the project config's) is only a fallback, see recoverCustomInstalls.
func recoverOpts(home string, info *docker.ImageInfo, opts tools.BuildOptions) tools.BuildOptions {
	opts.BaseOverride = docker.RecoveredBaseOverride(info, opts)
	opts.AptPackages, _ = docker.RecoveredAptPackages(info, opts)
	opts.AquaPackages = docker.RecoverList(info.Aqua)
	opts.CustomInstalls = recoverCustomInstalls(home, info, opts.CustomInstalls)
	return opts
}

// recoverCustomInstalls returns the custom installs info was built with from the store under home. When they aren't stored
// (an older image, or built from another machine), it looks the image's install names up in configInstalls and warns about any missing.
func recoverCustomInstalls(home string, info *docker.ImageInfo, configInstalls []agenticrc.CustomInstall) []agenticrc.CustomInstall {
	if installs, ok := agentichome.LoadCustomInstalls(home, info.CustomInstallsHash); ok {
		return installs
	}

	var installs []agenticrc.CustomInstall
	var missing []string
	for name := range strings.SplitSeq(info.CustomInstalls, ",") {
		if name == "" {
			continue
		}

		named := func(ci agenticrc.CustomInstall) bool { return ci.Name == name }
		idx := slices.IndexFunc(configInstalls, named)
		if idx < 0 {
			missing = append(missing, name)
			continue
		}
		installs = append(installs, configInstalls[idx])
	}

	if len(missing) > 0 {
		names := strings.Join(missing, ", ")
		logging.Warnf("%s: custom installs %s not found in .agenticrc.toml, rebuilding without them", info.Image, names)
	}
	return installs
}

// reportBeforeUpdate prints the predicted version line from an upstream check, skipping inconclusive ones.
func reportBeforeUpdate(installedLabel, latest string, newer, ok bool) {
	if !ok {
		return
	}

	before := tools.ParseVersion(installedLabel)
	if newer {
		reportVersionChange(before, latest)
	} else {
		reportVersionChange(before, before)
	}
}

// reportVersionChange prints "version: X -> Y" or "version: X (up to date)".
func reportVersionChange(before, after string) {
	if after == "" {
		return
	}

	if before == "" {
		logging.Detailf("version: %s", after)
		return
	}

	if before != after {
		logging.Detailf("version: %s -> %s", before, after)
	} else {
		logging.Detailf("version: %s (up to date)", after)
	}
}

// mergeVersions combines recovered per-layer versions with user overrides, with overrides winning.
func mergeVersions(recovered, overrides map[string]string) map[string]string {
	merged := make(map[string]string, len(recovered)+len(overrides))
	maps.Copy(merged, recovered)

	for name, ver := range overrides {
		if ver != "" {
			merged[name] = ver
		}
	}

	return merged
}

// hasNewAptPackages returns true if any package in requested is not present in existing.
func hasNewAptPackages(requested, existing []string) bool {
	for _, pkg := range requested {
		if !slices.Contains(existing, pkg) {
			return true
		}
	}
	return false
}
