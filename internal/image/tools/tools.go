// Package tools builds the tool and sidecar images.
package tools

import (
	"slices"

	"github.com/dylanvgils/agentic-cli/internal/image/tool"
)

// ImageInfo is the image metadata a tool stage is built with.
type ImageInfo struct {
	// Extras are the image's extra layers, e.g. java.
	Extras []string
}

// BuildConfig is what a tool's image needs.
type BuildConfig = tool.Build

// Install is a tool's vendor install script, checked against Checksum before it runs.
type Install = tool.Install

// Env is an environment variable.
type Env = tool.Env

// RuntimeConfig holds the runtime configuration for a tool container.
type RuntimeConfig = tool.Runtime

// ToolConfig holds the full configuration for a tool container.
type ToolConfig = tool.Tool

// HasExtra reports whether the image has extra layer name.
func (c ImageInfo) HasExtra(name string) bool {
	return slices.Contains(c.Extras, name)
}

// VersionScript returns the filename for a language's version-check helper script.
func VersionScript(lang string) string {
	return "agentic-version-" + lang
}
