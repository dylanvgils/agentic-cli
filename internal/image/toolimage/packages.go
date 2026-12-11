package toolimage

// layerPackages lists the apt packages each layer needs; extras declare only what "base" doesn't already have.
var layerPackages = map[string][]string{
	baseStageName: {"curl", "wget", "git", "gpg", "ca-certificates", "tzdata", "jq", "python3"},
	LayerDotnet:   {"apt-transport-https"},
	LayerJava:     {"apt-transport-https"},
	LayerNode:     {"libatomic1"},
}

// BasePackages returns the apt packages installed on every image, regardless of extras or user configuration.
func BasePackages() []string {
	return append([]string(nil), layerPackages[baseStageName]...)
}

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
func collectPackages(extras, userPkgs []string) []string {
	expanded := expandPackages(extras)
	return MergePackages(expanded, userPkgs)
}

// expandPackages expands layer names to their package lists.
func expandPackages(extras []string) []string {
	var all []string
	for _, name := range append([]string{baseStageName}, extras...) {
		all = append(all, layerPackages[name]...)
	}
	return all
}
