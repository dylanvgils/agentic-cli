// Package tools contains the tool defaults and custom configuration per tool.
package tools

import (
	"maps"
	"slices"

	"github.com/dylanvgils/agentic-cli/internal/image/tool"
)

// Configs maps tool names to their container configuration.
var Configs = map[string]ToolConfig{
	toolClaude: {
		Name:  toolClaude,
		Build: claudeBuild(),
		Runtime: RuntimeConfig{
			Setup:                     setupClaude,
			Mounts:                    claudeMounts,
			EphemeralDirs:             claudeEphemeralDirs,
			AllowedHosts:              claudeAllowedHosts,
			CredentialPresets:         claudeCredentialPresets,
			WebSearchTool:             "WebSearch",
			MarketplaceMount:          marketplaceMount,
			InstructionsFile:          claudeInstructionsFile,
			InstructionsContainerPath: claudeInstructionsContainerPath,
		},
	},
	toolCopilot: {
		Name:  toolCopilot,
		Build: copilotBuild(),
		Runtime: RuntimeConfig{
			Setup:                     setupCopilot,
			Mounts:                    copilotMounts,
			EphemeralDirs:             copilotEphemeralDirs,
			AllowedHosts:              copilotAllowedHosts,
			CredentialPresets:         copilotCredentialPresets,
			MarketplaceMount:          marketplaceMount,
			InstructionsFile:          copilotInstructionsFile,
			InstructionsContainerPath: copilotInstructionsContainerPath,
		},
	},
	toolOpencode: {
		Name:  toolOpencode,
		Build: opencodeBuild(),
		Runtime: RuntimeConfig{
			Setup:                     setupOpencode,
			Mounts:                    opencodeMounts,
			EphemeralDirs:             opencodeEphemeralDirs,
			AllowedHosts:              opencodeAllowedHosts,
			CredentialPresets:         opencodeCredentialPresets,
			InstructionsFile:          opencodeInstructionsFile,
			InstructionsContainerPath: opencodeInstructionsContainerPath,
		},
	},
	toolPi: {
		Name:  toolPi,
		Build: piBuild(),
		Runtime: RuntimeConfig{
			Setup:                     setupPi,
			Mounts:                    piMounts,
			EphemeralDirs:             piEphemeralDirs,
			AllowedHosts:              piAllowedHosts,
			CredentialPresets:         piCredentialPresets,
			InstructionsFile:          piInstructionsFile,
			InstructionsContainerPath: piInstructionsContainerPath,
		},
	},
}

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

// Registry returns the known tools.
func Registry() *tool.Registry {
	all := slices.Collect(maps.Values(Configs))
	return tool.NewRegistry(all...)
}

// CheckTool returns an error if name isn't a known tool.
func CheckTool(name string) error {
	registry := Registry()
	return registry.Check(name)
}

// ImageName returns the Docker image name for tool in namespace, or an error if the tool or namespace is invalid.
func ImageName(name, namespace string) (string, error) {
	registry := Registry()
	return registry.ImageName(name, namespace)
}

// Names returns the sorted list of known tool names.
func Names() []string {
	registry := Registry()
	return registry.Names()
}

// VersionScript returns the filename for a language's version-check helper script.
func VersionScript(lang string) string {
	return "agentic-version-" + lang
}
