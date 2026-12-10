// Package tools contains the tool defaults and custom configuration per tool.
package tools

import (
	"fmt"
	"maps"
	"net/http"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/image/instructions"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// validNamespace is a Docker repository name component, so an image name never points at another registry or account.
var validNamespace = regexp.MustCompile(`^[a-z0-9]+([._-][a-z0-9]+)*$`)

// Configs maps tool names to their container configuration.
var Configs = map[string]ToolConfig{
	toolClaude: {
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

// BuildConfig is what a tool's image needs; toolStage renders the stage every tool shares from it.
type BuildConfig struct {
	// Install runs the tool's vendor install script.
	Install Install
	// AptPackages are Debian packages the tool needs.
	AptPackages []string
	// Extras are the extra layers the tool needs, built in whatever the user selects.
	Extras []string
	// PathDirs are prepended to PATH before the install, for an install into the user's home.
	PathDirs []string
	// Env is the tool's environment, set after the install.
	Env []Env
	// HomeDirs are created in the tool user's home, relative to it.
	HomeDirs []string
	// VersionCommand prints the installed version.
	VersionCommand string
	// MarketplacesScript registers the mounted marketplaces in the entrypoint; empty if unsupported.
	MarketplacesScript string
	// LatestVersion fetches the latest upstream version.
	LatestVersion func(client *http.Client) (string, error)
}

// Install is a tool's vendor install script, checked against Checksum before it runs.
type Install struct {
	URL      string
	Checksum string
	// Args are passed to the script.
	Args []string
	// BuildArgs are set while the image builds only.
	BuildArgs []Env
	// AsUser runs the script as the tool user instead of root.
	AsUser bool
	// After are shell commands run after the script, e.g. moving the binary onto PATH.
	After []string
}

// Env is an environment variable.
type Env struct {
	Key   string
	Value string
}

// RuntimeConfig holds the runtime configuration for a tool container.
type RuntimeConfig struct {
	Setup func(toolHome string) error
	// Mounts is the tool's baseline volume mounts; user-configured mounts are merged on top.
	Mounts func() []string
	// EphemeralDirs are the dirs the tool writes outside its mounts; it needs at least /tmp.
	EphemeralDirs func() []sandbox.EphemeralDir
	// AllowedHosts is the tool's baseline egress allowlist; user-configured hosts are merged on top.
	AllowedHosts []string
	// CredentialPresets are the presets the tool uses; entries with others skip it.
	CredentialPresets []string
	// WebSearchTool names the tool's built-in web search when it runs on the model provider's side, past the allowlist; empty if none.
	WebSearchTool string
	// MarketplaceMount returns the mount spec for a synced marketplace clone; nil if unsupported.
	MarketplaceMount func(name, url string) string
	// InstructionsFile is the tool's global instructions file, slash-separated and relative to the tools dir.
	InstructionsFile string
	// InstructionsContainerPath is the container-side mount target for a per-run instructions snapshot.
	InstructionsContainerPath string
}

// ToolConfig holds the full configuration for a tool container.
type ToolConfig struct {
	Build   BuildConfig
	Runtime RuntimeConfig
}

// HasExtra reports whether the image has extra layer name.
func (c ImageInfo) HasExtra(name string) bool {
	return slices.Contains(c.Extras, name)
}

// InstructionsHostPath returns the persistent host-side path to the tool's global instructions file.
func (c RuntimeConfig) InstructionsHostPath(toolHome string) string {
	file := filepath.FromSlash(c.InstructionsFile)
	return filepath.Join(toolHome, ToolsDirName, file)
}

// WriteInstructions writes content as the managed block of the tool's global instructions file.
func (c RuntimeConfig) WriteInstructions(toolHome, content string) error {
	return instructions.WriteManaged(filepath.Join(toolHome, ToolsDirName), c.InstructionsHostPath(toolHome), content)
}

// CheckTool returns an error if name isn't a known tool.
func CheckTool(name string) error {
	if _, ok := Configs[name]; !ok {
		available := strings.Join(Names(), ", ")
		return fmt.Errorf("unknown tool %q, available: %s", name, available)
	}
	return nil
}

// ImageName returns the Docker image name for tool in namespace, or an error if the tool or namespace is invalid.
func ImageName(name, namespace string) (string, error) {
	if err := CheckTool(name); err != nil {
		return "", err
	}
	if !validNamespace.MatchString(namespace) {
		return "", fmt.Errorf("invalid namespace %q: use lowercase letters and digits, separated by '.', '_' or '-'", namespace)
	}
	return namespace + "-" + name, nil
}

// ParseImageName splits an image name into namespace and tool by matching its suffix against
// the known tool names, e.g. "myproject-claude" -> ("myproject", "claude", true).
func ParseImageName(image string) (namespace, tool string, ok bool) {
	for _, tool := range Names() {
		suffix := "-" + tool
		if before, ok0 := strings.CutSuffix(image, suffix); ok0 {
			return before, tool, true
		}
	}
	return "", "", false
}

// Names returns the sorted list of known tool names.
func Names() []string {
	return slices.Sorted(maps.Keys(Configs))
}

// VersionScript returns the filename for a language's version-check helper script.
func VersionScript(lang string) string {
	return "agentic-version-" + lang
}
