// Package clean removes agentic's images and shared Docker resources for `agentic clean` and `agentic prune`.
package clean

import (
	"github.com/dylanvgils/agentic-cli/internal/config/agentichome"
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
	runs     RunningTools
	runtimes []ImageCleaner // other runtimes holding copies of the tool images, cleaned best-effort
	home     string         // agentic data dir, for the custom installs store and sidecar state
}

// Target is one image to remove, with the label to report it under.
type Target struct {
	Label string
	Image string
}

// Plan is what Apply removes; SharedResources adds the shared images and network, Data the tools' data dirs.
type Plan struct {
	Targets         []Target
	SharedResources bool
	Data            []string
}

// storedRefs are the custom installs hashes and tool names agentic's images record.
type storedRefs struct {
	customInstalls map[string]bool
	tools          map[string]bool
}

// Scope describes which tool images Resolve should target.
type Scope struct {
	// Tool is the tool to resolve in Namespace, or the one tool an All resolve narrows to (empty means every tool).
	Tool      string
	Namespace string
	All       bool
	// Data also removes the tools' data dirs, those of tools agentic no longer knows included.
	Data bool
}

// New returns a Service cleaning agentic state under home and registry's tool images from every runtime; runs tells
// which tools' data is in use.
func New(home string, d Docker, registry *tools.Registry, runs RunningTools, runtimes ...ImageCleaner) *Service {
	return &Service{
		docker:   d,
		tools:    registry,
		runs:     runs,
		runtimes: runtimes,
		home:     home,
	}
}

// Resolve returns the plan for scope; a bare All also removes the shared resources. With Data, a tool agentic doesn't
// know resolves to its data dir alone.
func (s *Service) Resolve(scope Scope) (Plan, error) {
	plan, err := s.resolveImages(scope)
	if err != nil || !scope.Data {
		return plan, err
	}

	plan.Data, err = s.resolveData(scope)
	return plan, err
}

// Apply removes plan's images from every runtime, with SharedResources the shared resources, then plan's data dirs;
// active runs keep theirs.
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

// Prune removes leftovers of interrupted runs, dangling images, with logs every run's logs and, if confirmCache
// approves, the build cache.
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

// removeTargets removes each target's image, then the stored custom installs and tools no image uses anymore.
func (s *Service) removeTargets(targets []Target) error {
	inUse, err := s.imagesInUse()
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
		s.pruneStore(before)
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

	// Interrupted runs go first, so only active runs keep the global images
	if _, err := s.docker.SweepRuns(s.home); err != nil {
		return err
	}
	if err := s.cleanGlobalImages(); err != nil {
		return err
	}

	logging.Step("network")
	return s.docker.RemoveNetwork()
}

// cleanGlobalImages removes the global proxy, dind and aqua images, keeping those an active run uses.
func (s *Service) cleanGlobalImages() error {
	inUse, err := s.imagesInUse()
	if err != nil {
		return err
	}

	for _, image := range []string{sidecars.ProxyImage, sidecars.DindImage, sidecars.AquaImage} {
		if stepKept(image, inUse[image]) {
			continue
		}
		if err := s.docker.CleanImage(image); err != nil {
			return err
		}
	}
	return nil
}

// resolveImages returns the image plan for scope; with Data, a tool agentic doesn't know has no image to remove.
func (s *Service) resolveImages(scope Scope) (Plan, error) {
	if scope.All {
		targets, err := s.resolveAll(scope.Tool)
		return Plan{Targets: targets, SharedResources: scope.Tool == ""}, err
	}

	_, known := s.tools.Get(scope.Tool)
	if scope.Data && !known {
		return Plan{}, s.requireData(scope.Tool)
	}
	image, err := s.tools.ImageName(scope.Namespace, scope.Tool)
	if err != nil {
		return Plan{}, err
	}
	return Plan{Targets: []Target{{Label: image, Image: image}}}, nil
}

func (s *Service) resolveAll(filterTool string) ([]Target, error) {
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
		targets = append(targets, Target{Label: info.Namespace + "/" + info.Tool, Image: info.Image})
	}

	return targets, nil
}

// imagesInUse returns the images of agentic's running containers.
func (s *Service) imagesInUse() (map[string]bool, error) {
	containers, err := s.docker.ListRunningContainers()
	if err != nil {
		return nil, err
	}

	inUse := make(map[string]bool, len(containers))
	for _, c := range containers {
		inUse[c.Image] = true
	}
	return inUse, nil
}

// storedRefs returns the custom installs hashes and tool names recorded on agentic's images.
func (s *Service) storedRefs() (storedRefs, error) {
	images, err := s.docker.ListAllImages()
	if err != nil {
		return storedRefs{}, err
	}

	refs := storedRefs{
		customInstalls: make(map[string]bool),
		tools:          make(map[string]bool),
	}
	for _, info := range images {
		if info.CustomInstallsHash != "" {
			refs.customInstalls[info.CustomInstallsHash] = true
		}
		refs.tools[info.Tool] = true
	}
	return refs, nil
}

// pruneStore deletes the stored refs in before that no image records anymore. Best-effort, and only for refs seen in
// this Docker context.
func (s *Service) pruneStore(before storedRefs) {
	after, err := s.storedRefs()
	if err != nil {
		return
	}

	s.removeUnused(before.customInstalls, after.customInstalls, agentichome.RemoveCustomInstalls)
	s.removeUnused(before.tools, after.tools, agentichome.RemoveCustomTool)
}

// removeUnused removes each ref in before that after lacks, ignoring errors.
func (s *Service) removeUnused(before, after map[string]bool, remove func(home, ref string) error) {
	for ref := range before {
		if !after[ref] {
			_ = remove(s.home, ref)
		}
	}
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
