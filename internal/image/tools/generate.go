package tools

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
)

// BuildOptions controls how a tool image is built.
type BuildOptions struct {
	BaseOverride        []string                  // overrides the tool's default base extras
	BaseExact           bool                      // true when set via --base-exact: BaseOverride is authoritative even if empty, skips rc.Build.Bases and per-image label recovery
	NoCache             bool                      // disable layer cache for all steps
	Pull                bool                      // re-pull base images from the registry before building
	CacheFrom           []string                  // external build cache sources, passed to docker build --cache-from
	CacheTo             []string                  // external build cache destinations, passed to docker build --cache-to
	CacheBust           string                    // non-empty to bust the tool stage's cache via its CACHEBUST build arg (used by update)
	Versions            map[string]string         // layer name → version override, e.g. {"node": "22", "java": "21"}
	AptPackages         []string                  // additional apt packages to install in the base stage
	AptExact            bool                      // true when set via --apt-exact: AptPackages is authoritative even if empty, skips rc.Build.AptPackages and per-image label recovery
	AquaPackages        []string                  // pinned aqua registry packages, installed after any --base extras and before CustomInstalls
	VerifyApt           bool                      // run pre-build apt-cache check for AptPackages
	Registry            string                    // registry prefix for base images (e.g. "myregistry.example.com")
	CustomInstalls      []agenticrc.CustomInstall // non-apt tools installed via arbitrary shell commands, applied after any --base extras
	SkipInstallChecksum bool                      // bypass installer script checksum verification via the SKIP_INSTALL_CHECKSUM build arg
}

// Overrides returns the base and apt overrides as report lines, e.g. "base: java, dotnet"; an exact empty override reads "(none, exact)".
func (o BuildOptions) Overrides() []string {
	var lines []string
	if len(o.BaseOverride) > 0 {
		lines = append(lines, "base: "+strings.Join(o.BaseOverride, ", "))
	} else if o.BaseExact {
		lines = append(lines, "base: (none, exact)")
	}
	if len(o.AptPackages) > 0 {
		lines = append(lines, "apt: "+strings.Join(o.AptPackages, ", "))
	} else if o.AptExact {
		lines = append(lines, "apt: (none, exact)")
	}
	if len(o.AquaPackages) > 0 {
		lines = append(lines, "aqua: "+strings.Join(o.AquaPackages, ", "))
	}
	return lines
}

// ForTool returns the BuildOptions with the tool's required extra layers added to BaseOverride.
func (o BuildOptions) ForTool(tool string) BuildOptions {
	cfg, _ := registry.Get(tool)
	required := cfg.Build.Extras
	if len(required) == 0 {
		return o
	}
	combined := slices.Concat(o.BaseOverride, required)
	o.BaseOverride = sortByKnownExtras(combined)
	return o
}

// GenerateDockerfile returns the Dockerfile content for the named tool without building it.
func GenerateDockerfile(tool string, opts BuildOptions) (string, error) {
	toolOpts := opts.ForTool(tool)
	stages, err := composeStages(tool, toolOpts.BaseOverride, toolOpts)
	if err != nil {
		return "", err
	}
	return dockerfile.File{Stages: stages}.Render(), nil
}

// composeStages assembles the full list of Dockerfile stages: node base + requested extras + tool.
func composeStages(tool string, extras []string, opts BuildOptions) ([]dockerfile.Stage, error) {
	pkgs := collectPackages(extras, opts.AptPackages)
	base := debianStage(opts.Versions[BaseLayer], opts.Registry, pkgs)

	extraList, prev, err := buildExtraStages(extras, opts.Versions)
	if err != nil {
		return nil, err
	}

	stages := []dockerfile.Stage{base}
	stages = append(stages, extraList...)

	if len(opts.AquaPackages) > 0 {
		copyStage := aquaPackagesStage(prev)
		installStage := aquaStage(base.From.As, opts.AquaPackages)
		stages = append(stages, installStage, copyStage)
		prev = copyStage.From.As
	}

	if len(opts.CustomInstalls) > 0 {
		customStage := customInstallsStage(prev, opts.CustomInstalls)
		stages = append(stages, customStage)
		prev = customStage.From.As
	}

	toolStage, err := resolveToolStage(tool, prev, ImageInfo{Extras: extras})
	if err != nil {
		return nil, err
	}

	stages = append(stages, toolStage)
	return stages, nil
}

// buildExtraStages chains extra stages (e.g. java, dotnet, go) on base, each building FROM the previous, returning the stages and the final stage name.
func buildExtraStages(extras []string, versions map[string]string) ([]dockerfile.Stage, string, error) {
	var stages []dockerfile.Stage
	prev := baseStageName

	for _, extra := range extras {
		ver := versions[extra]
		stage, err := extraStage(extra, prev, ver)
		if err != nil {
			return nil, "", err
		}
		stages = append(stages, stage)
		prev = extra
	}

	return stages, prev, nil
}

// resolveToolStage returns tool's Dockerfile stage on prevStage for img with cache-busting instructions prepended right after FROM.
func resolveToolStage(tool, prevStage string, img ImageInfo) (dockerfile.Stage, error) {
	cfg, ok := registry.Get(tool)
	if !ok {
		return dockerfile.Stage{}, fmt.Errorf("unknown tool %q", tool)
	}

	stage := buildToolStage(tool, prevStage, cfg.Build, img)
	prepend := cacheBustInstructions()
	skipChecksum := skipInstallChecksumArg()
	prepend = append(prepend, skipChecksum)
	stage.Instructions = append(prepend, stage.Instructions...)
	return stage, nil
}

// sortByKnownExtras returns a deduplicated copy of extras sorted by their position in knownExtras.
func sortByKnownExtras(extras []string) []string {
	seen := make(map[string]bool, len(extras))
	deduped := make([]string, 0, len(extras))
	for _, e := range extras {
		if !seen[e] {
			seen[e] = true
			deduped = append(deduped, e)
		}
	}

	slices.SortFunc(deduped, func(a, b string) int {
		return cmp.Compare(slices.Index(knownExtras, a), slices.Index(knownExtras, b))
	})

	return deduped
}
