package docker

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/dylanvgils/agentic-cli/internal/config/agentichome"
	"github.com/dylanvgils/agentic-cli/internal/image/buildsteps"
	"github.com/dylanvgils/agentic-cli/internal/image/layers"
	"github.com/dylanvgils/agentic-cli/internal/image/toolimage"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/infra/buildinfo"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// recoverExtras parses an agentic.base label into extra layer names, e.g. "node@24.2.0,java@21.0.1" -> ["node", "java"].
func recoverExtras(baseLabel string) []string {
	var extras []string

	for part := range strings.SplitSeq(baseLabel, ",") {
		name, _, _ := strings.Cut(part, "@")
		if name == "" {
			continue
		}
		extras = append(extras, name)
	}

	return extras
}

// RecoverVersionArgs parses a version-args or version-pins label into a layer name -> version map
// (e.g. "node@24,java@17" -> {"node": "24", "java": "17"}) for merging into BuildOptions.Versions.
func RecoverVersionArgs(versionArgsLabel string) map[string]string {
	versions := make(map[string]string)

	for part := range strings.SplitSeq(versionArgsLabel, ",") {
		name, ver, ok := strings.Cut(part, "@")
		if ok && name != "" && ver != "" {
			versions[name] = ver
		}
	}

	return versions
}

// requestedBases returns the requested bases label, or every base of an image built before that label.
func requestedBases(labels map[string]string) string {
	if requested, ok := labels[labelRequestedBases]; ok {
		return requested
	}
	extras := recoverExtras(labels[labelBase])
	return strings.Join(extras, ",")
}

// RecoverList parses a comma-separated label value.
func RecoverList(listLabel string) []string {
	var pkgs []string
	for pkg := range strings.SplitSeq(listLabel, ",") {
		if pkg = strings.TrimSpace(pkg); pkg != "" {
			pkgs = append(pkgs, pkg)
		}
	}
	return pkgs
}

// RecoveredBaseOverride returns the bases set in opts, else info's requested ones.
func RecoveredBaseOverride(info *ImageInfo, opts toolimage.BuildOptions) []string {
	if !opts.BaseExact && len(opts.BaseOverride) == 0 {
		return RecoverList(info.RequestedBases)
	}
	return opts.BaseOverride
}

// RecoveredAptPackages merges opts.AptPackages with packages recovered from info's agentic.apt label, unless opts.AptExact; recovered is nil when recovery was skipped.
func RecoveredAptPackages(info *ImageInfo, opts toolimage.BuildOptions) (merged, recovered []string) {
	if opts.AptExact || info.Apt == "" {
		return opts.AptPackages, nil
	}
	recovered = RecoverList(info.Apt)
	return toolimage.MergePackages(recovered, opts.AptPackages), recovered
}

// RecordedTool returns the custom tool name as info records it.
func RecordedTool(name string, info *ImageInfo, toolHome string) (tools.Tool, error) {
	hash := ""
	if info != nil {
		hash = info.DefinitionHash
	}
	definition, err := agentichome.RecordedTool(toolHome, name, hash)
	if err != nil {
		return tools.Tool{}, err
	}
	return tools.FromConfig(definition), nil
}

// IsFresh reports whether timeLabel is within interval; an empty or invalid one isn't.
func IsFresh(timeLabel string, interval time.Duration) bool {
	t, ok := parseLabelTime(timeLabel)
	return ok && time.Since(t) < interval
}

// NewCacheBust returns a new CACHEBUST value; share it so targets reuse layers.
func NewCacheBust() string {
	return time.Now().UTC().Format(time.RFC3339Nano)
}

// NewAptRefresh returns today, so images built on one day share their apt packages.
func NewAptRefresh() string {
	today := time.Now().UTC().Truncate(24 * time.Hour)
	return formatLabelTime(today)
}

// AptRefresh returns refreshed while within interval, else a new one.
func AptRefresh(refreshed string, interval time.Duration) string {
	if IsFresh(refreshed, interval) {
		return refreshed
	}

	return NewAptRefresh()
}

// SharedAptRefresh returns the start of the current interval, the same on every machine.
func SharedAptRefresh(interval time.Duration) string {
	start := time.Now().UTC().Truncate(interval)
	return formatLabelTime(start)
}

// NewPulled returns the agentic.pulled label value of an image pulled now.
func NewPulled() string {
	return formatLabelTime(time.Now())
}

// label builds a --label=key=value Docker flag.
func label(key, value string) string {
	return arg("label", sandbox.LabelEntry(key, value))
}

// buildBaseLabel constructs the agentic.base label value from the extra layers and their detected versions.
func buildBaseLabel(extras []string, extraVersions map[string]string) string {
	var parts []string
	for _, extra := range extras {
		part := extra
		if ver := extraVersions[extra]; ver != "" {
			part += "@" + ver
		}
		parts = append(parts, part)
	}
	return strings.Join(parts, ",")
}

// VersionArgsLabel returns the agentic.version-args label: each layer's override or default version.
func VersionArgsLabel(set *layers.Set, names []string, overrides map[string]string) string {
	var parts []string

	for _, name := range names {
		ver := overrides[name]
		if ver == "" {
			layer, _ := set.Get(name)
			ver = layer.Version
		}
		if ver != "" {
			parts = append(parts, name+"@"+ver)
		}
	}

	return strings.Join(parts, ",")
}

// buildVersionPinsLabel returns the agentic.version-pins label, sorted by layer.
func buildVersionPinsLabel(pins map[string]string) string {
	var parts []string
	for _, name := range slices.Sorted(maps.Keys(pins)) {
		if ver := pins[name]; ver != "" {
			parts = append(parts, name+"@"+ver)
		}
	}
	return strings.Join(parts, ",")
}

// formatLabelTime formats t as the UTC timestamp string used by agentic's timestamp-valued labels.
func formatLabelTime(t time.Time) string {
	return t.UTC().Format("2006-01-02T15:04:05Z")
}

// parseLabelTime parses a timestamp previously formatted by formatLabelTime.
func parseLabelTime(s string) (time.Time, bool) {
	t, err := time.Parse("2006-01-02T15:04:05Z", s)
	return t, err == nil
}

// buildBuiltLabel returns the current UTC time formatted as the agentic.built label value.
func buildBuiltLabel() string {
	return formatLabelTime(time.Now())
}

// imageLabelPairs lists every agentic image label paired with its value on info.
func imageLabelPairs(info ImageInfo) []struct{ key, value string } {
	return []struct{ key, value string }{
		{labelNamespace, info.Namespace},
		{labelTool, info.Tool},
		{labelToolDefinition, info.DefinitionHash},
		{labelToolVersion, info.Version},
		{labelBase, info.Base},
		{labelRequestedBases, info.RequestedBases},
		{labelVersionArgs, info.VersionArgs},
		{labelVersionPins, info.VersionPins},
		{labelApt, info.Apt},
		{labelAqua, info.Aqua},
		{labelCustomInstalls, info.CustomInstalls},
		{labelCustomInstallsHash, info.CustomInstallsHash},
		{labelBuilt, info.Built},
		{labelPulled, info.Pulled},
		{labelCLIVersion, info.CLIVersion},
		{labelCacheBust, info.CacheBust},
		{labelAptRefreshed, info.AptRefreshed},
	}
}

// RestampImage marks image as freshly built by this CLI, keeping its other labels from info.
func (c *Client) RestampImage(image string, info ImageInfo) error {
	info.Built = buildBuiltLabel()
	info.CLIVersion = buildinfo.Version
	return c.stampLabels(image, info)
}

// stampLabels relabels image with sandbox.LabelProject plus info's non-empty labels and requested bases.
func (c *Client) stampLabels(image string, info ImageInfo) error {
	args := []string{"build", label(sandbox.LabelProject, sandbox.LabelProjectVal)}

	for _, p := range imageLabelPairs(info) {
		// Stamped even when empty, see requestedBases
		if p.value != "" || p.key == labelRequestedBases {
			args = append(args, label(p.key, p.value))
		}
	}

	args = append(args, arg("tag", image), "-")
	dockerfile := strings.NewReader("FROM " + image + "\n")
	if _, err := c.runWithStdin(dockerfile, args...); err != nil {
		return fmt.Errorf("label %s: %w", image, err)
	}
	return nil
}

// stampImageLabels stamps the built image's versions; opts exclude the tool's own bases.
func (c *Client) stampImageLabels(image string, t tools.Tool, opts toolimage.BuildOptions) error {
	toolOpts := opts.ForTool(t, c.layers)

	customInstallNames := make([]string, len(opts.CustomInstalls))
	for i, install := range opts.CustomInstalls {
		customInstallNames[i] = install.Name
	}

	info := inputInfo(t, c.layers, opts)
	info.Namespace = strings.TrimSuffix(image, "-"+t.Name)
	info.Tool = t.Name
	info.Base = c.collectBaseLabel(image, toolOpts.BaseOverride)
	info.CustomInstalls = strings.Join(customInstallNames, ",")
	info.Built = buildBuiltLabel()
	info.CLIVersion = buildinfo.Version
	info.CacheBust = opts.CacheBust
	info.Version = c.runVersionScript(image, buildsteps.VersionScript(t.Name))

	return c.stampLabels(image, info)
}

// SameInputs reports whether info was built from t and opts, up to the tool's install.
func SameInputs(info *ImageInfo, t tools.Tool, set *layers.Set, opts toolimage.BuildOptions) bool {
	recorded := ImageInfo{
		DefinitionHash:     info.DefinitionHash,
		RequestedBases:     info.RequestedBases,
		VersionArgs:        info.VersionArgs,
		VersionPins:        info.VersionPins,
		Apt:                info.Apt,
		Aqua:               info.Aqua,
		CustomInstallsHash: info.CustomInstallsHash,
		AptRefreshed:       info.AptRefreshed,
	}

	return recorded == inputInfo(t, set, opts)
}

// inputInfo returns the labels that record what t's install step builds on.
func inputInfo(t tools.Tool, set *layers.Set, opts toolimage.BuildOptions) ImageInfo {
	toolOpts := opts.ForTool(t, set)
	buildLayers := layers.BuildLayers(toolOpts.BaseOverride)

	return ImageInfo{
		DefinitionHash:     t.DefinitionHash,
		RequestedBases:     strings.Join(opts.BaseOverride, ","),
		VersionArgs:        VersionArgsLabel(set, buildLayers, opts.Versions),
		VersionPins:        buildVersionPinsLabel(opts.Versions),
		Apt:                strings.Join(opts.AptPackages, ","),
		Aqua:               strings.Join(opts.AquaPackages, ","),
		CustomInstallsHash: agentichome.CustomInstallsHash(opts.CustomInstalls),
		AptRefreshed:       opts.AptRefresh,
	}
}
