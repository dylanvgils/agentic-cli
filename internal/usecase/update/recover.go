package update

import (
	"maps"
	"slices"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/config/agentichome"
	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/image/toolimage"
	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
)

// recoverOpts fills opts from info; only pinned layer versions carry over.
func recoverOpts(home string, info *docker.ImageInfo, opts toolimage.BuildOptions) toolimage.BuildOptions {
	opts.BaseOverride = recoveredBaseOverride(info, opts)
	pins := docker.RecoverVersionArgs(info.VersionPins)
	opts.Versions = mergeVersions(pins, opts.Versions)
	opts.AptPackages, _ = recoveredAptPackages(info, opts)
	opts.AquaPackages = docker.RecoverList(info.Aqua)
	opts.CustomInstalls = recoverCustomInstalls(home, info, opts.CustomInstalls)
	return opts
}

// recoveredBaseOverride returns the bases set in opts, else info's requested ones.
func recoveredBaseOverride(info *docker.ImageInfo, opts toolimage.BuildOptions) []string {
	if !opts.BaseExact && len(opts.BaseOverride) == 0 {
		return docker.RecoverList(info.RequestedBases)
	}

	return opts.BaseOverride
}

// recoveredAptPackages adds info's packages to opts' unless exact, and returns info's.
func recoveredAptPackages(info *docker.ImageInfo, opts toolimage.BuildOptions) (merged, recovered []string) {
	if opts.AptExact || info.Apt == "" {
		return opts.AptPackages, nil
	}

	recovered = docker.RecoverList(info.Apt)
	return toolimage.MergePackages(recovered, opts.AptPackages), recovered
}

// recoverCustomInstalls returns info's stored custom installs, else its configInstalls.
func recoverCustomInstalls(
	home string, info *docker.ImageInfo, configInstalls []agenticrc.CustomInstall,
) []agenticrc.CustomInstall {
	if installs, ok := agentichome.LoadCustomInstalls(home, info.CustomInstallsHash); ok {
		return installs
	}

	// Not stored for an older image, or one built on another machine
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
		logging.Warnf("%s: custom installs %s not found in .agenticrc.toml, a rebuild leaves them out", info.Image, names)
	}
	return installs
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
