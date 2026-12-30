package toolimage

import (
	"maps"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/image/layers"
)

// BuildFlags carries the flag-derived values BuildOptionsFor needs.
type BuildFlags struct {
	Bases               []string
	BasesExact          *[]string // non-nil (even &[]string{}) triggers exact mode, overriding rc.Build.Bases entirely
	VersionOverrides    map[string]string
	AptPackages         []string
	AptPackagesExact    *[]string // non-nil (even &[]string{}) triggers exact mode, overriding rc.Build.AptPackages entirely
	NoCache             bool
	Pull                bool
	CacheFrom           []string
	CacheTo             []string
	Registry            string
	SkipInstallChecksum bool
}

// BuildOptionsFor merges in with rc into the effective BuildOptions.
func BuildOptionsFor(in BuildFlags, rc *agenticrc.Config, set *layers.Set) BuildOptions {
	opts := flagOptions(in)
	opts.BaseOverride = bases(in, rc, set)
	opts.Versions = layerVersions(in.VersionOverrides, rc.Build.Versions)
	opts.AptPackages = aptPackages(in, rc)
	opts.VerifyApt = len(opts.AptPackages) > 0
	opts.AquaPackages = MergePackages(rc.Build.AquaPackages, nil)
	opts.CustomInstalls = rc.Build.CustomInstalls
	return opts
}

// UpdateOptionsFor is BuildOptionsFor for update, where the image is the default, not rc.
func UpdateOptionsFor(in BuildFlags, baseSet, aptSet bool, rc *agenticrc.Config, set *layers.Set) BuildOptions {
	opts := flagOptions(in)
	opts.Versions = layerVersions(in.VersionOverrides, nil)
	opts.CustomInstalls = rc.Build.CustomInstalls

	if baseSet {
		opts.BaseOverride = bases(in, rc, set)
	}

	if aptSet {
		opts.AptPackages = aptPackages(in, rc)
	}

	return opts
}

// flagOptions returns the options that only the flags set.
func flagOptions(in BuildFlags) BuildOptions {
	return BuildOptions{
		BaseExact:           in.BasesExact != nil,
		NoCache:             in.NoCache,
		Pull:                in.Pull,
		CacheFrom:           in.CacheFrom,
		CacheTo:             in.CacheTo,
		AptExact:            in.AptPackagesExact != nil,
		Registry:            in.Registry,
		SkipInstallChecksum: in.SkipInstallChecksum,
	}
}

// bases returns the exact flag bases, else the config's plus the flag's, in set's order.
func bases(in BuildFlags, rc *agenticrc.Config, set *layers.Set) []string {
	if in.BasesExact != nil {
		return set.SortExtras(*in.BasesExact)
	}

	merged := MergePackages(rc.Build.Bases, in.Bases)
	return set.SortExtras(merged)
}

// layerVersions returns the configured version per layer, overridden by flagOverrides.
func layerVersions(flagOverrides, configured map[string]string) map[string]string {
	merged := make(map[string]string, len(configured))
	maps.Copy(merged, configured)

	for name, v := range flagOverrides {
		if v != "" {
			merged[name] = v
		}
	}

	return merged
}

// aptPackages returns the exact flag packages, else the config's plus the flag's.
func aptPackages(in BuildFlags, rc *agenticrc.Config) []string {
	if in.AptPackagesExact != nil {
		return MergePackages(nil, *in.AptPackagesExact)
	}

	return MergePackages(rc.Build.AptPackages, in.AptPackages)
}
