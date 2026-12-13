package toolimage

import (
	"slices"

	"github.com/dylanvgils/agentic-cli/internal/image/layers"
)

// MergePackages appends additional to base, deduplicating while preserving declaration order.
func MergePackages(base, additional []string) []string {
	seen := make(map[string]bool)
	var result []string

	all := slices.Concat(base, additional)
	for _, pkg := range all {
		if !seen[pkg] {
			seen[pkg] = true
			result = append(result, pkg)
		}
	}

	return result
}

// collectPackages merges the base packages, extra layers' packages, and user-supplied apt packages, deduplicating.
func collectPackages(set *layers.Set, extras, userPkgs []string) []string {
	expanded := set.Packages(extras)
	return MergePackages(expanded, userPkgs)
}
