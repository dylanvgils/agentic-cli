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
	"github.com/dylanvgils/agentic-cli/internal/image/layers"
	"github.com/dylanvgils/agentic-cli/internal/image/toolimage"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
	"github.com/dylanvgils/agentic-cli/internal/infra/version"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// autoPullInterval bounds how often an automatic --pull may hit the registry again for the same image.
const autoPullInterval = 24 * time.Hour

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
	Name  string
	Image string
	Opts  toolimage.BuildOptions
	// Defined is the project's approved definition of the tool, saved once rebuilt; nil for any other tool
	Defined *agenticrc.Tool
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
	approved, err := agentichome.CheckSettings(req.Project, s.home, agenticrc.PhaseBuild, approver)
	if err != nil {
		return Plan{}, err
	}

	rc := approved.Config()
	if err := s.tools.SetFromConfig(rc.Tools...); err != nil {
		return Plan{}, err
	}

	namespace := precedence.Namespace(req.Scope.NamespaceFlag, rc)
	opts := toolimage.UpdateOptionsFor(req.Flags, req.BaseSet, req.AptSet, rc, s.layers)
	targets, err := s.resolveTargets(req, namespace, opts)
	if err != nil {
		return Plan{}, err
	}
	for i := range targets {
		if defined, ok := rc.Tool(targets[i].Name); ok {
			targets[i].Defined = &defined
		}
	}
	return Plan{Targets: targets}, nil
}

// DryRun prints each target's Dockerfile, with its recovered options, instead of building it.
func (s *Service) DryRun(plan Plan) error {
	for _, t := range plan.Targets {
		toolConfig, ok := s.tools.Get(t.Name)
		if !ok {
			return fmt.Errorf("unknown tool %q", t.Name)
		}

		content, err := toolimage.GenerateDockerfile(toolConfig, s.layers, t.Opts)
		if err != nil {
			return err
		}
		sandbox.PrintDryRunText(t.Name+" Dockerfile", content)
	}
	return nil
}

// Apply rebuilds each target, stopping at the first failure, then prunes; one shared cache bust lets namespaces reuse
// layers, and each update resets `agentic run`'s update check.
func (s *Service) Apply(plan Plan) error {
	cacheBust := docker.NewCacheBust()
	for _, t := range plan.Targets {
		t.Opts.CacheBust = cacheBust
		if err := s.apply(t.Name, t.Image, t.Opts); err != nil {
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

	// Best effort: a failed cleanup never fails the update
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

// resolveTargets returns every image (All) or the tool's image in namespace.
func (s *Service) resolveTargets(req Request, namespace string, opts toolimage.BuildOptions) ([]Target, error) {
	if req.Scope.All {
		return s.resolveAll(req.Scope.Tool, opts, req.PullExplicit)
	}

	target, err := s.resolveTool(req.Scope.Tool, namespace, opts, req.PullExplicit)
	if err != nil {
		return nil, err
	}
	return []Target{target}, nil
}

// apply rebuilds image for tool, reporting version, base/apt and layer changes before the build starts.
func (s *Service) apply(name, image string, opts toolimage.BuildOptions) error {
	logging.Step(image)
	info, err := s.docker.InspectImage(image)
	if err != nil {
		info = nil
	}

	toolUpToDate := s.toolUpToDate(name, info)
	for _, line := range opts.Overrides() {
		logging.Detail(line)
	}
	changes := layerChanges(s.layers, info, opts)
	reportLayerChanges(changes)

	upToDate := toolUpToDate && len(changes) == 0
	return s.rebuild(name, image, info, upToDate, opts)
}

// toolUpToDate reports info's tool version against upstream; false when unbuilt or inconclusive.
func (s *Service) toolUpToDate(name string, info *docker.ImageInfo) bool {
	if info == nil {
		return false
	}

	latest, newer, ok := s.latestToolVersion(name, info.Version)
	reportBeforeUpdate(info.Version, latest, newer, ok)
	return ok && !newer
}

func (s *Service) resolveAll(filterTool string, opts toolimage.BuildOptions, pullExplicit bool) ([]Target, error) {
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
		if _, ok := s.tools.Get(info.Tool); !ok {
			continue
		}
		recovered := recoverOpts(s.home, info, opts)
		toolOpts := applyPullThrottle(recovered, info, pullExplicit)
		targets = append(targets, Target{Name: info.Tool, Image: info.Image, Opts: toolOpts})
	}
	return targets, nil
}

// resolveTool returns name's target in namespace, recovering its build options when the image is built.
func (s *Service) resolveTool(name, namespace string, opts toolimage.BuildOptions, pullExplicit bool) (Target, error) {
	image, err := s.tools.ImageName(namespace, name)
	if err != nil {
		return Target{}, err
	}

	info, err := s.docker.InspectImage(image)
	if err != nil {
		return Target{}, err
	}

	toolOpts := opts
	if info != nil {
		toolOpts = recoverOpts(s.home, info, opts)
	}
	toolOpts = applyPullThrottle(toolOpts, info, pullExplicit)

	return Target{Name: name, Image: image, Opts: toolOpts}, nil
}

// rebuild restamps an up-to-date image, or rebuilds it with base/version/apt recovered from info's labels.
func (s *Service) rebuild(tool, image string, info *docker.ImageInfo, upToDate bool, opts toolimage.BuildOptions) error {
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

	return s.docker.BuildTool(tool, image, opts)
}

// recoverRebuildOpts fills opts with the base and apt packages info was built with; it verifies apt only when
// the user's packages add to the recovered ones.
func recoverRebuildOpts(info *docker.ImageInfo, opts toolimage.BuildOptions) toolimage.BuildOptions {
	userPkgs := opts.AptPackages
	opts.BaseOverride = docker.RecoveredBaseOverride(info, opts)

	var recoveredPkgs []string
	opts.AptPackages, recoveredPkgs = docker.RecoveredAptPackages(info, opts)
	if recoveredPkgs != nil {
		opts.VerifyApt = len(userPkgs) > 0 && hasNewAptPackages(userPkgs, recoveredPkgs)
	}
	return opts
}

// rebuildCacheBust returns the cache bust of a rebuild: info's when the image is up to date and the cache is kept, so
// Docker's cache doesn't fall back to a stale unrelated build, else opts' or a new one.
func rebuildCacheBust(opts toolimage.BuildOptions, info *docker.ImageInfo, upToDate bool) string {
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
func applyPullThrottle(opts toolimage.BuildOptions, info *docker.ImageInfo, pullExplicit bool) toolimage.BuildOptions {
	if pullExplicit || info == nil {
		return opts
	}

	if docker.PullIsFresh(info.Pulled, autoPullInterval) {
		opts.Pull = false
	}

	return opts
}

// recoverOpts fills opts from what info was built with; opts.CustomInstalls (the project config's) is only a fallback, see recoverCustomInstalls.
// Only pinned layer versions carry over.
func recoverOpts(home string, info *docker.ImageInfo, opts toolimage.BuildOptions) toolimage.BuildOptions {
	opts.BaseOverride = docker.RecoveredBaseOverride(info, opts)
	pins := docker.RecoverVersionArgs(info.VersionPins)
	opts.Versions = mergeVersions(pins, opts.Versions)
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

	before := version.Parse(installedLabel)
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

// layerChanges returns the layer versions opts resolve to that differ from info's, as layerChange lines.
func layerChanges(set *layers.Set, info *docker.ImageInfo, opts toolimage.BuildOptions) []string {
	if info == nil {
		return nil
	}

	names := layers.BuildLayers(opts.BaseOverride)
	wantLabel := docker.VersionArgsLabel(set, names, opts.Versions)
	want := docker.RecoverVersionArgs(wantLabel)
	have := docker.RecoverVersionArgs(info.VersionArgs)

	var changes []string
	for _, name := range names {
		if want[name] != have[name] {
			changes = append(changes, layerChange(name, have[name], want[name]))
		}
	}
	return changes
}

// reportLayerChanges prints changes under "layers:", or nothing without changes.
func reportLayerChanges(changes []string) {
	if len(changes) == 0 {
		return
	}

	logging.Detail("layers:")
	for _, change := range changes {
		logging.Detail("  " + change)
	}
}

// layerChange returns "name: before -> after", or "name: after" for a layer the image lacked.
func layerChange(name, before, after string) string {
	if before == "" {
		return name + ": " + after
	}
	return name + ": " + before + " -> " + after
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
