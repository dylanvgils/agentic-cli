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
	if err := s.tools.SetFromConfig(rc.Tools...); err != nil {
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

// Apply rebuilds each target, then prunes; a failed target gets a warning and is named in the returned error. One shared
// cache bust lets namespaces reuse layers, and each update resets `agentic run`'s update check.
func (s *Service) Apply(plan Plan) error {
	cacheBust := docker.NewCacheBust()
	var failed []string
	for _, t := range plan.Targets {
		t.Opts.CacheBust = cacheBust
		if err := s.apply(t); err != nil {
			logging.Warnf("%s: %v", t.Image, err)
			failed = append(failed, t.Image)
			continue
		}
		if err := agentichome.RecordToolBuilt(s.home, t.Tool.Name, t.Defined); err != nil {
			logging.Warnf("could not record the build of %s: %v", t.Tool.Name, err)
		}
	}

	// Best effort: a failed cleanup never fails the update
	_, _ = s.docker.PruneImages()

	if len(failed) > 0 {
		return fmt.Errorf("update failed for %s", strings.Join(failed, ", "))
	}
	return nil
}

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
func (s *Service) resolveTargets(req Request, namespace string, rc *agenticrc.Config, opts toolimage.BuildOptions) (Plan, error) {
	if req.Scope.All {
		return s.resolveAll(req.Scope.Tool, opts, req.PullExplicit)
	}

	target, err := s.resolveTool(req.Scope.Tool, namespace, rc, opts, req.PullExplicit)
	if err != nil {
		return Plan{}, err
	}
	return Plan{Targets: []Target{target}}, nil
}

// apply rebuilds t's image, reporting version, base/apt and layer changes before the build starts.
func (s *Service) apply(t Target) error {
	logging.Step(t.Image)
	info, err := s.docker.InspectImage(t.Image)
	if err != nil {
		info = nil
	}

	toolUpToDate := s.toolUpToDate(t.Tool, info)
	for _, line := range t.Opts.Overrides() {
		logging.Detail(line)
	}
	toolOpts := t.Opts.ForTool(t.Tool, s.layers)
	changes := layerChanges(s.layers, info, toolOpts)
	reportLayerChanges(changes)

	sameDefinition := info != nil && info.DefinitionHash == t.Tool.DefinitionHash
	upToDate := toolUpToDate && sameDefinition && len(changes) == 0
	return s.rebuild(t, info, upToDate)
}

// toolUpToDate reports info's version of t against upstream; false when unbuilt or inconclusive.
func (s *Service) toolUpToDate(t tools.Tool, info *docker.ImageInfo) bool {
	if info == nil {
		return false
	}

	latest, newer, ok := s.latestToolVersion(t.Build.LatestVersion, info.Version)
	reportBeforeUpdate(info.Version, latest, newer, ok)
	return ok && !newer
}

// resolveAll returns the plan for every allowed image with a known definition.
func (s *Service) resolveAll(filterTool string, opts toolimage.BuildOptions, pullExplicit bool) (Plan, error) {
	cfg, err := agentichome.LoadConfig(s.home)
	if err != nil {
		return Plan{}, err
	}

	var filters []docker.ImageFilter
	if filterTool != "" {
		filters = append(filters, docker.ToolFilter(filterTool))
	}

	images, err := s.docker.ListAllImages(filters...)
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
		t, err := docker.RecordedTool(info.Tool, info, s.tools, s.home)
		if err != nil {
			logging.Warnf("skipping %s: %v", info.Image, err)
			plan.Skipped = true
			continue
		}
		recovered := recoverOpts(s.home, info, opts)
		toolOpts := applyPullThrottle(recovered, info, pullExplicit)
		plan.Targets = append(plan.Targets, Target{Tool: t, Image: info.Image, Opts: toolOpts})
	}

	configFile := agentichome.ConfigFile(s.home)
	for _, tool := range slices.Sorted(maps.Keys(disallowed)) {
		logging.Warnf("skipping %s: not in allowed_tools of %s", tool, configFile)
		plan.Skipped = true
	}
	return plan, nil
}

// resolveTool returns name's target in namespace, recovering its build options when the image is built.
func (s *Service) resolveTool(
	name, namespace string, rc *agenticrc.Config, opts toolimage.BuildOptions, pullExplicit bool,
) (Target, error) {
	image, err := s.tools.ImageName(namespace, name)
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

	if info != nil {
		opts = recoverOpts(s.home, info, opts)
	}
	target.Opts = applyPullThrottle(opts, info, pullExplicit)
	return target, nil
}

// target returns image's target without options, preferring rc's definition.
func (s *Service) target(name, image string, info *docker.ImageInfo, rc *agenticrc.Config) (Target, error) {
	target := Target{Image: image}
	if t, ok := s.tools.Builtin(name); ok {
		target.Tool = t
		return target, nil
	}
	if defined, ok := rc.Tool(name); ok {
		target.Tool = tools.FromConfig(defined)
		target.Defined = &defined
		return target, nil
	}

	t, err := docker.RecordedTool(name, info, s.tools, s.home)
	target.Tool = t
	return target, err
}

// rebuild restamps t's up-to-date image, or rebuilds it as info records.
func (s *Service) rebuild(t Target, info *docker.ImageInfo, upToDate bool) error {
	opts := t.Opts
	opts.VerifyApt = len(opts.AptPackages) > 0

	if info != nil {
		if !opts.NoCache && !opts.Pull && upToDate {
			return s.docker.RestampImage(t.Image, *info)
		}
		opts = recoverRebuildOpts(info, opts)
	}
	opts.CacheBust = rebuildCacheBust(opts, info, upToDate)

	if err := agentichome.SaveCustomInstalls(s.home, opts.CustomInstalls); err != nil {
		return fmt.Errorf("saving custom installs: %w", err)
	}

	return s.docker.BuildTool(t.Tool, t.Image, opts)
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

// layerChanges returns the layer versions that differ from info's, removed ones last.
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
		delete(have, name)
	}
	for _, name := range slices.Sorted(maps.Keys(have)) {
		changes = append(changes, layerChange(name, have[name], "removed"))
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
