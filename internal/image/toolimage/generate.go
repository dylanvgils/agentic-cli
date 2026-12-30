// Package toolimage builds the tool images.
package toolimage

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
	"github.com/dylanvgils/agentic-cli/internal/image/layers"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
)

// BuildOptions controls how a tool image is built.
type BuildOptions struct {
	BaseOverride        []string                  // overrides the tool's default base extras
	BaseExact           bool                      // true when set via --base-exact: BaseOverride is authoritative even if empty, skips rc.Build.Bases and per-image label recovery
	NoCache             bool                      // disable layer cache for all steps
	Pull                bool                      // re-pull base images from the registry before building
	CacheFrom           []string                  // external build cache sources, passed to docker build --cache-from
	CacheTo             []string                  // external build cache destinations, passed to docker build --cache-to
	CacheBust           string                    // CACHEBUST build arg; a new value reinstalls the tool
	AptRefresh          string                    // APT_REFRESH build arg; a new value reinstalls the apt packages
	Pulled              string                    // last base image pull, kept by a build that doesn't pull
	Versions            map[string]string         // layer name to version override, e.g. {"node": "22", "java": "21"}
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

// NeedsNewCacheBust reports whether an image's own cache bust can't be reused for this build.
func (o BuildOptions) NeedsNewCacheBust() bool {
	// Skipping the checksum changes the install step, so the old key can match an older install
	return o.NoCache || o.SkipInstallChecksum
}

// ForTool returns the BuildOptions with t's required extra layers added to BaseOverride.
// Idempotent: BuildTool and GenerateDockerfile both apply it.
func (o BuildOptions) ForTool(t tools.Tool, set *layers.Set) BuildOptions {
	required := t.Build.Extras
	if len(required) == 0 {
		return o
	}
	combined := slices.Concat(o.BaseOverride, required)
	o.BaseOverride = set.SortExtras(combined)
	return o
}

// GenerateDockerfile returns t's Dockerfile content without building it.
func GenerateDockerfile(t tools.Tool, set *layers.Set, opts BuildOptions) (string, error) {
	toolOpts := opts.ForTool(t, set)
	stages, err := composeStages(t, set, toolOpts.BaseOverride, toolOpts)
	if err != nil {
		return "", err
	}
	return dockerfile.File{Stages: stages}.Render(), nil
}

// CheckBases returns an error if rc defines tool name with an unknown base.
func CheckBases(set *layers.Set, rc *agenticrc.Config, name string) error {
	tool, _ := rc.Tool(name)
	if _, err := lookupExtras(set, tool.Build.Bases); err != nil {
		return fmt.Errorf("tool %q: build.bases: %w", name, err)
	}
	return nil
}

// composeStages assembles the full list of Dockerfile stages: the base + requested extras + tool.
func composeStages(t tools.Tool, set *layers.Set, extras []string, opts BuildOptions) ([]dockerfile.Stage, error) {
	extraLayers, err := lookupExtras(set, extras)
	if err != nil {
		return nil, err
	}

	pkgs := collectPackages(set, extras, opts.AptPackages)
	baseLayer, _ := set.Get(layers.BaseName)
	baseVersion := cmp.Or(opts.Versions[layers.BaseName], baseLayer.Version)
	base := layers.BaseStage(baseVersion, opts.Registry, pkgs)
	base.Instructions = append([]dockerfile.Instruction{aptRefreshArg()}, base.Instructions...)

	extraList, prev := buildExtraStages(extraLayers, opts.Versions)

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

	toolStage := resolveToolStage(t, prev, extraLayers)
	stages = append(stages, toolStage)
	return stages, nil
}

// lookupExtras returns the extra layers named extras, erroring on an unknown name.
func lookupExtras(set *layers.Set, extras []string) ([]layers.Layer, error) {
	found := make([]layers.Layer, len(extras))
	for i, name := range extras {
		layer, ok := set.Get(name)
		if !ok || layer.Stage == nil {
			valid := strings.Join(set.Extras(), ", ")
			return nil, fmt.Errorf("unknown base %q (valid: %s)", name, valid)
		}
		found[i] = layer
	}
	return found, nil
}

// buildExtraStages chains extras on base, each at its versions entry or default; it returns the stages and the last stage name.
func buildExtraStages(extras []layers.Layer, versions map[string]string) ([]dockerfile.Stage, string) {
	var stages []dockerfile.Stage
	prev := layers.BaseStageName

	for _, extra := range extras {
		ver := cmp.Or(versions[extra.Name], extra.Version)
		stage := extra.Stage(prev, ver)
		stages = append(stages, stage)
		prev = extra.Name
	}

	return stages, prev
}

// resolveToolStage returns t's stage on prevStage with the extras' entrypoint blocks and cache busting.
func resolveToolStage(t tools.Tool, prevStage string, extras []layers.Layer) dockerfile.Stage {
	stage := buildToolStage(t, prevStage, extras)
	prepend := cacheBustInstructions()
	skipChecksum := skipInstallChecksumArg()
	prepend = append(prepend, skipChecksum)
	stage.Instructions = append(prepend, stage.Instructions...)
	return stage
}

// aptRefreshArg declares APT_REFRESH, part of the cache key of the RUNs after it.
func aptRefreshArg() dockerfile.Instruction {
	return dockerfile.Arg{
		Key:     "APT_REFRESH",
		Default: "",
	}
}

// cacheBustInstructions declares CACHEBUST and references it in a no-op RUN, so --build-arg CACHEBUST=<value> busts the rest of the stage's cache.
func cacheBustInstructions() []dockerfile.Instruction {
	return []dockerfile.Instruction{
		dockerfile.Arg{Key: "CACHEBUST", Default: ""},
		dockerfile.Run{Command: `: "${CACHEBUST}"`},
	}
}

// skipInstallChecksumArg declares SKIP_INSTALL_CHECKSUM, so --build-arg SKIP_INSTALL_CHECKSUM=true bypasses installer script checksum verification for tools that check it.
func skipInstallChecksumArg() dockerfile.Instruction {
	return dockerfile.Arg{Key: "SKIP_INSTALL_CHECKSUM", Default: "false"}
}
