package update

import (
	"maps"
	"slices"

	"github.com/dylanvgils/agentic-cli/internal/image/layers"
	"github.com/dylanvgils/agentic-cli/internal/image/toolimage"
	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
	"github.com/dylanvgils/agentic-cli/internal/infra/version"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
)

// reportRequest prints t's base and apt overrides, then its layer changes since info.
func (s *Service) reportRequest(t Target, info *docker.ImageInfo) {
	for _, line := range t.Opts.Overrides() {
		logging.Detail(line)
	}

	toolOpts := t.Opts.ForTool(t.Tool, s.layers)
	changes := layerChanges(s.layers, info, toolOpts)
	reportLayerChanges(changes)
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

// reportAptRefresh prints a line when info's apt packages get reinstalled.
func reportAptRefresh(info *docker.ImageInfo, aptRefresh string) {
	if info != nil && info.AptRefreshed != aptRefresh {
		logging.Detail("apt packages: refresh")
	}
}

// reportSkippedChecksum prints a line when info's skipped install checksum gets checked.
func reportSkippedChecksum(info *docker.ImageInfo, opts toolimage.BuildOptions) {
	wasSkipped := info != nil && info.ChecksumSkipped != ""
	if wasSkipped && !opts.SkipInstallChecksum {
		logging.Detail("install checksum: was skipped, check again")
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

// layerChange returns "name: before -> after", or "name: after" for a layer the image lacked.
func layerChange(name, before, after string) string {
	if before == "" {
		return name + ": " + after
	}
	return name + ": " + before + " -> " + after
}
