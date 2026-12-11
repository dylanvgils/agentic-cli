package toolimage

import (
	"github.com/dylanvgils/agentic-cli/internal/image/layers"
)

// MergePackages appends additional to base, deduplicating while preserving declaration order.
func MergePackages(base, additional []string) []string {
	seen := make(map[string]bool)
	var result []string

	for _, pkg := range append(base, additional...) {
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
