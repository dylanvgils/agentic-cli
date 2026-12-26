// Package clean removes agentic's images and shared Docker resources for `agentic clean` and `agentic prune`.
package clean

import (
	"slices"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/config/agentichome"
	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/image/sidecars"
	"github.com/dylanvgils/agentic-cli/internal/image/toolimage"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
)

// Service removes agentic-owned images from every runtime and shared Docker resources.
type Service struct {
	docker   Docker
	tools    *tools.Registry
	runs     ActiveRuns
	runtimes []ImageCleaner // other runtimes holding copies of the tool images, cleaned best-effort
	home     string         // agentic data dir, for the custom installs store and sidecar state
}

// Target is one tool image to remove, with the label to report it under.
type Target struct {
	Label string
	Tool  string
	Image string
}

// Plan is what Apply removes; SharedResources adds the shared images and network, Data the tools' data dirs.
type Plan struct {
	Targets         []Target
	SharedResources bool
	Data            []string
}

// storedRefs are the custom install and tool definition hashes images record.
type storedRefs struct {
	customInstalls map[string]bool
	definitions    map[string]bool
}

// Scope describes which tool images Resolve should target.
type Scope struct {
	// Tool is the tool to resolve in Namespace, or the one tool an All resolve narrows to (empty means every tool).
	Tool      string
	Namespace string
	All       bool
	// WholeNamespace targets every tool in Namespace, so an empty Tool never does by accident.
	WholeNamespace bool
	// Data also removes the tools' data dirs, also of unknown tools.
	Data bool
}

// New returns a Service cleaning agentic state under home and registry's tool images from every runtime.
func New(home string, d Docker, registry *tools.Registry, runs ActiveRuns, runtimes ...ImageCleaner) *Service {
	return &Service{
		docker:   d,
		tools:    registry,
		runs:     runs,
		runtimes: runtimes,
		home:     home,
	}
}

// Resolve returns the plan for scope; a bare All also removes the shared resources.
func (s *Service) Resolve(scope Scope) (Plan, error) {
	plan, err := s.resolveImages(scope)
	if err != nil || !scope.Data {
		return plan, err
	}

	plan.Data, err = s.resolveData(scope)
	return plan, err
}

// Apply removes plan's images from every runtime, its shared resources and its data dirs; active runs keep theirs.
func (s *Service) Apply(plan Plan) error {
	if err := s.removeTargets(plan.Targets); err != nil {
		return err
	}
	if plan.SharedResources {
		logging.Separate()
		if err := s.removeSharedResources(); err != nil {
			return err
		}
	}
	if len(plan.Data) == 0 {
		return nil
	}

	logging.Separate()
	return s.removeData(plan.Data)
}

// CleanProxy removes the proxy image, unless an active run uses it.
func (s *Service) CleanProxy() error {
	s.sweepInterrupted()
	return s.cleanSidecarImages(sidecars.ProxyImage)
}

// Prune removes leftovers of interrupted runs, dangling images, tool definitions no image records, with logs every
// run's logs and, if confirmCache approves, the build cache.
func (s *Service) Prune(logs bool, confirmCache func() bool) error {
	swept, err := s.docker.SweepRuns(s.home)
	if err != nil {
		return err
	}
	stepRemoved("leftover sidecars", swept.Sidecars)
	stepRemoved("leftover run networks", swept.Networks)

	if err := stepReclaimed("dangling agentic images", s.docker.PruneImages); err != nil {
		return err
	}
	if err := s.pruneUnusedDefinitions(); err != nil {
		return err
	}

	if logs {
		logging.Step("run logs")
		logging.Prune(s.home, 0)
	}

	if !confirmCache() {
		logging.Step("build cache (kept)")
		return nil
	}
	return stepReclaimed("build cache", s.docker.PruneBuildCache)
}

// removeTargets removes the targets' images, then the stored entries no image uses.
func (s *Service) removeTargets(targets []Target) error {
	if len(targets) == 0 {
		return nil
	}

	s.sweepInterrupted()
	inUse, err := s.runs.RunningImages()
	if err != nil {
		return err
	}
	before, beforeErr := s.storedRefs()

	for _, t := range targets {
		if stepKept(t.Label, inUse[t.Image]) {
			continue
		}
		// The dockerd image is built FROM the tool image, so it goes first
		for _, image := range []string{toolimage.DockerdImage(t.Image), t.Image} {
			if err := s.removeImage(image); err != nil {
				return err
			}
		}
	}

	if beforeErr == nil {
		s.pruneStore(before, targets)
	}
	return nil
}

// removeImage removes image from Docker, then best-effort from every other runtime.
func (s *Service) removeImage(image string) error {
	if err := s.docker.CleanImage(image); err != nil {
		return err
	}
	for _, r := range s.runtimes {
		if err := r.CleanImage(image); err != nil {
			logging.Warnf("kept %s: %v", image, err)
		}
	}
	return nil
}

// removeSharedResources removes the base and sidecar images, leftover runs and agentic-net; active runs keep theirs.
func (s *Service) removeSharedResources() error {
	logging.Info("removing shared resources")

	logging.Step("base")
	if err := s.docker.CleanBaseImages(); err != nil {
		return err
	}

	// Interrupted runs go first, so only active runs keep an image
	if _, err := s.docker.SweepRuns(s.home); err != nil {
		return err
	}
	if err := s.cleanSidecarImages(sidecars.ProxyImage, sidecars.DindImage, sidecars.AquaImage); err != nil {
		return err
	}

	logging.Step("network")
	return s.docker.RemoveNetwork()
}

// cleanSidecarImages removes the given sidecar images, keeping those an active run uses.
func (s *Service) cleanSidecarImages(images ...string) error {
	inUse, err := s.runs.RunningImages()
	if err != nil {
		return err
	}

	for _, image := range images {
		if stepKept(image, inUse[image]) {
			continue
		}
		if err := s.docker.CleanImage(image); err != nil {
			return err
		}
	}
	return nil
}

// sweepInterrupted removes interrupted runs, so only active runs keep an image; a failure only warns.
func (s *Service) sweepInterrupted() {
	if _, err := s.docker.SweepRuns(s.home); err != nil {
		logging.Warnf("could not remove every interrupted run: %v", err)
	}
}

// resolveImages returns the image plan for scope.
func (s *Service) resolveImages(scope Scope) (Plan, error) {
	if scope.All {
		var filters []docker.ImageFilter
		if scope.Tool != "" {
			filters = append(filters, docker.ToolFilter(scope.Tool))
		}
		targets, err := s.listTargets(filters...)
		return Plan{Targets: targets, SharedResources: scope.Tool == ""}, err
	}
	if scope.WholeNamespace {
		namespaceFilter := docker.NamespaceFilter(scope.Namespace)
		targets, err := s.listTargets(namespaceFilter)
		return Plan{Targets: targets}, err
	}

	if !s.tools.Knows(scope.Tool) {
		return s.resolveUnknown(scope)
	}
	image, err := s.tools.ImageName(scope.Namespace, scope.Tool)
	if err != nil {
		return Plan{}, err
	}
	return Plan{Targets: []Target{{Label: image, Tool: scope.Tool, Image: image}}}, nil
}

// resolveUnknown returns the plan for a tool only its image labels or data know.
func (s *Service) resolveUnknown(scope Scope) (Plan, error) {
	toolFilter := docker.ToolFilter(scope.Tool)
	namespaceFilter := docker.NamespaceFilter(scope.Namespace)
	images, err := s.docker.ListAllImages(toolFilter, namespaceFilter)
	if err != nil {
		return Plan{}, err
	}

	var targets []Target
	for _, info := range images {
		if info.IsToolImage() {
			targets = append(targets, Target{Label: info.Image, Tool: info.Tool, Image: info.Image})
		}
	}
	if len(targets) > 0 {
		return Plan{Targets: targets}, nil
	}
	if scope.Data {
		return Plan{}, s.requireData(scope.Tool)
	}
	return Plan{}, s.tools.Check(scope.Tool)
}

// listTargets returns a target per tool that has an image matching filters, known or not.
func (s *Service) listTargets(filters ...docker.ImageFilter) ([]Target, error) {
	images, err := s.docker.ListAllImages(filters...)
	if err != nil {
		return nil, err
	}

	listed := make(map[string]bool, len(images))
	for _, info := range images {
		listed[info.Image] = true
	}

	var targets []Target
	for _, info := range images {
		toolImage, isDockerd := dockerdToolImage(info)
		switch {
		case info.IsToolImage():
			targets = append(targets, Target{
				Label: info.Namespace + "/" + info.Tool,
				Tool:  info.Tool,
				Image: info.Image,
			})
		// Else it goes with its tool image
		case isDockerd && !listed[toolImage]:
			tool := strings.TrimPrefix(toolImage, info.Namespace+"-")
			targets = append(targets, Target{
				Label: info.Namespace + "/" + tool,
				Tool:  tool,
				Image: toolImage,
			})
		}
	}

	return targets, nil
}

// storedRefs returns the storedRefs of agentic's images.
func (s *Service) storedRefs() (storedRefs, error) {
	images, err := s.docker.ListAllImages()
	if err != nil {
		return storedRefs{}, err
	}

	refs := storedRefs{
		customInstalls: make(map[string]bool),
		definitions:    make(map[string]bool),
	}
	for _, info := range images {
		if info.CustomInstallsHash != "" {
			refs.customInstalls[info.CustomInstallsHash] = true
		}
		if info.DefinitionHash != "" {
			refs.definitions[info.DefinitionHash] = true
		}
	}
	return refs, nil
}

// pruneStore deletes before's installs and targets' definitions no image records.
func (s *Service) pruneStore(before storedRefs, targets []Target) {
	after, err := s.storedRefs()
	if err != nil {
		return
	}

	for hash := range before.customInstalls {
		if !after.customInstalls[hash] {
			_ = agentichome.RemoveCustomInstalls(s.home, hash)
		}
	}
	s.pruneDefinitions(after, targets)
}

// pruneDefinitions deletes the stored definitions of targets' tools that inUse lacks.
func (s *Service) pruneDefinitions(inUse storedRefs, targets []Target) {
	cleaned := make(map[string]bool, len(targets))
	for _, t := range targets {
		cleaned[t.Tool] = true
	}

	for _, t := range s.unusedDefinitions(inUse) {
		if cleaned[t.Name] {
			hash := agentichome.CustomToolHash(t)
			_ = agentichome.RemoveCustomTool(s.home, hash)
		}
	}
}

// pruneUnusedDefinitions deletes and lists the definitions no image records.
func (s *Service) pruneUnusedDefinitions() error {
	refs, err := s.storedRefs()
	if err != nil {
		return err
	}

	var names []string
	for _, t := range s.unusedDefinitions(refs) {
		hash := agentichome.CustomToolHash(t)
		if err := agentichome.RemoveCustomTool(s.home, hash); err != nil {
			logging.Warnf("kept %s definition: %v", t.Name, err)
			continue
		}
		names = append(names, t.Name)
	}

	slices.Sort(names)
	names = slices.Compact(names)
	stepRemoved("unused tool definitions", names)
	return nil
}

// unusedDefinitions returns the stored definitions inUse lacks.
func (s *Service) unusedDefinitions(inUse storedRefs) []agenticrc.Tool {
	// A broken file is already warned about at startup
	stored, _ := agentichome.LoadCustomTools(s.home)

	var unused []agenticrc.Tool
	for _, t := range stored {
		hash := agentichome.CustomToolHash(t)
		if !inUse.definitions[hash] {
			unused = append(unused, t)
		}
	}
	return unused
}

// dockerdToolImage returns the name of the tool image a dockerd image belongs to, or false for any other image.
func dockerdToolImage(info *docker.ImageInfo) (string, bool) {
	if info.DockerdParent == "" {
		return "", false
	}
	return strings.CutSuffix(info.Image, "-"+toolimage.DockerdImageSuffix)
}

// stepKept reports label, marked as kept when an active run uses it; returns inUse.
func stepKept(label string, inUse bool) bool {
	if inUse {
		logging.Stepf("%s (in use, kept)", label)
	} else {
		logging.Step(label)
	}
	return inUse
}

// stepRemoved lists the names removed under label, or "none".
func stepRemoved(label string, names []string) {
	logging.Step(label)
	if len(names) == 0 {
		logging.Detail("none")
	}
	for _, name := range names {
		logging.Detail(name)
	}
}

// stepReclaimed runs prune under label and reports the space it reclaimed, if known.
func stepReclaimed(label string, prune func() (string, error)) error {
	logging.Step(label)
	size, err := prune()
	if err != nil {
		return err
	}

	if size != "" {
		logging.Detailf("reclaimed %s", size)
	}
	return nil
}
