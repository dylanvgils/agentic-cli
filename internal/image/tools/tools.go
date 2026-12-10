// Package tools builds the images agentic runs tools in: the base, runtime layers, each tool's stage and the sidecars.
package tools

import (
	"slices"
)

// ImageInfo is the image metadata a tool stage is built with.
type ImageInfo struct {
	// Extras are the image's extra layers, e.g. java.
	Extras []string
}

// HasExtra reports whether the image has extra layer name.
func (c ImageInfo) HasExtra(name string) bool {
	return slices.Contains(c.Extras, name)
}

// VersionScript returns the filename for a language's version-check helper script.
func VersionScript(lang string) string {
	return "agentic-version-" + lang
}
