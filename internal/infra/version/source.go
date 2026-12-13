package version

import (
	"regexp"
)

// versionRe matches the first semver-like token in a version label.
var versionRe = regexp.MustCompile(`[0-9]+(\.[0-9]+)*`)

// Format is how a Source is read.
type Format string

const (
	// FormatText is a plain-text version.
	FormatText Format = "text"
	// FormatJSON is a JSON document's "version" field.
	FormatJSON Format = "json"
	// FormatGitHub is a GitHub repo's latest release tag.
	FormatGitHub Format = "github"
)

// Source is where a latest version is published.
type Source struct {
	Format Format
	// Location is a URL, or owner/repo for FormatGitHub.
	Location string
}

// Parse extracts the first semver-like token from s, for normalizing version labels.
func Parse(s string) string {
	return versionRe.FindString(s)
}
