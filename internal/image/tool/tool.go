// Package tool defines a coding tool agentic builds an image for and runs: plain data the image and run code read.
package tool

import (
	"net/http"
	"path/filepath"

	"github.com/dylanvgils/agentic-cli/internal/image/instructions"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// Tool is a coding tool: its name is its command, image suffix and container user.
type Tool struct {
	Name    string
	Build   Build
	Runtime Runtime
}

// Build is what a tool's image needs; the image package renders the stage every tool shares from it.
type Build struct {
	// Install runs the tool's vendor install script.
	Install Install
	// AptPackages are Debian packages the tool needs.
	AptPackages []string
	// Extras are the extra layers the tool needs, e.g. "node", built in whatever the user selects.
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

// Runtime is what a tool's runs get.
type Runtime struct {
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

// InstructionsHostPath returns the persistent host-side path to the tool's global instructions file.
func (r Runtime) InstructionsHostPath(toolHome string) string {
	file := filepath.FromSlash(r.InstructionsFile)
	return filepath.Join(toolHome, ToolsDirName, file)
}

// WriteInstructions writes content as the managed block of the tool's global instructions file.
func (r Runtime) WriteInstructions(toolHome, content string) error {
	return instructions.WriteManaged(filepath.Join(toolHome, ToolsDirName), r.InstructionsHostPath(toolHome), content)
}
