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

// BuildOptionsFor merges in with rc into the effective BuildOptions, with bases in set's order.
func BuildOptionsFor(in BuildFlags, rc *agenticrc.Config, set *layers.Set) BuildOptions {
	opts := BuildOptions{}

	if in.BasesExact != nil {
		opts.BaseOverride = basesExact(set, *in.BasesExact)
		opts.BaseExact = true
	} else {
		opts.BaseOverride = bases(set, in.Bases, rc)
	}

	opts.NoCache = in.NoCache
	opts.Pull = in.Pull
	opts.CacheFrom = in.CacheFrom
	opts.CacheTo = in.CacheTo
	opts.Versions = layerVersions(in.VersionOverrides, rc)

	if in.AptPackagesExact != nil {
		opts.AptPackages = aptPackagesExact(*in.AptPackagesExact)
		opts.AptExact = true
	} else {
		opts.AptPackages = aptPackages(in.AptPackages, rc)
	}
	opts.VerifyApt = len(opts.AptPackages) > 0
	opts.Registry = in.Registry
	opts.AquaPackages = MergePackages(rc.Build.AquaPackages, nil)
	opts.CustomInstalls = rc.Build.CustomInstalls
	opts.SkipInstallChecksum = in.SkipInstallChecksum

	return opts
}

// UpdateOptionsFor is BuildOptionsFor for update: config bases, apt packages and versions apply only with their flags;
// aqua packages and custom installs come from the image.
func UpdateOptionsFor(in BuildFlags, baseSet, aptSet bool, rc *agenticrc.Config, set *layers.Set) BuildOptions {
	opts := BuildOptionsFor(in, rc, set)
	opts.Versions = layerVersions(in.VersionOverrides, &agenticrc.Config{})

	if !baseSet {
		opts.BaseOverride = nil
	}
	if !aptSet {
		opts.AptPackages = nil
	}
	opts.AquaPackages = nil

	return opts
}

// bases merges extra base layers from the project config with flagBases.
func bases(set *layers.Set, flagBases []string, rc *agenticrc.Config) []string {
	merged := MergePackages(rc.Build.Bases, flagBases)
	return set.SortExtras(merged)
}

// basesExact returns flagBases sorted by canonical order, ignoring rc.Build.Bases entirely.
func basesExact(set *layers.Set, flagBases []string) []string {
	return set.SortExtras(flagBases)
}

// layerVersions builds the per-layer version map with RC values as defaults, overridden by flagOverrides.
func layerVersions(flagOverrides map[string]string, rc *agenticrc.Config) map[string]string {
	merged := make(map[string]string, len(rc.Build.Versions))
	maps.Copy(merged, rc.Build.Versions)

	for name, v := range flagOverrides {
		if v != "" {
			merged[name] = v
		}
	}
	return merged
}

// aptPackages merges apt packages from the project config with flagPkgs.
func aptPackages(flagPkgs []string, rc *agenticrc.Config) []string {
	return MergePackages(rc.Build.AptPackages, flagPkgs)
}

// aptPackagesExact deduplicates flagPkgs while preserving order, ignoring rc.Build.AptPackages entirely.
func aptPackagesExact(flagPkgs []string) []string {
	return MergePackages(nil, flagPkgs)
}
