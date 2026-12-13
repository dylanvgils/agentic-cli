// Package tools defines the coding tool spec and its registry.
package tools

import (
	"path/filepath"
	"slices"

	"github.com/dylanvgils/agentic-cli/internal/image/instructions"
	"github.com/dylanvgils/agentic-cli/internal/infra/version"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// Tool is a coding tool; Name is its command, image suffix and user.
type Tool struct {
	Name    string
	Build   Build
	Runtime Runtime
}

// Build is what a tool's image needs.
type Build struct {
	// Install runs the tool's vendor install script.
	Install Install
	// AptPackages are Debian packages the tool needs.
	AptPackages []string
	// Extras are the extra layers the tool needs.
	Extras []string
	// PathDirs are prepended to PATH before the install.
	PathDirs []string
	// Env is the tool's environment, set after the install.
	Env []Env
	// HomeDirs are created in the tool user's home.
	HomeDirs []string
	// VersionCommand prints the installed version.
	VersionCommand string
	// MarketplacesScript registers mounted marketplaces; empty if unsupported.
	MarketplacesScript string
	// LatestVersion is where the latest version is published; zero if unknown.
	LatestVersion version.Source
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
	// After are shell commands run after the script.
	After []string
}

// Env is an environment variable.
type Env struct {
	Key   string
	Value string
}

// Runtime is what a tool's runs get.
type Runtime struct {
	// StateDirs are created in the tool's state dir.
	StateDirs []string
	// StateFiles are written in the tool's state dir if missing.
	StateFiles []StateFile
	// Mounts is the tool's baseline volume mounts; user-configured mounts are merged on top.
	Mounts []string
	// EphemeralDirs are the dirs the tool writes outside its mounts; it needs at least /tmp.
	EphemeralDirs []sandbox.EphemeralDir
	// AllowedHosts is the tool's baseline egress allowlist; user-configured hosts are merged on top.
	AllowedHosts []string
	// CredentialPresets are the presets the tool uses; entries with others skip it.
	CredentialPresets []string
	// WebSearchTool names the tool's built-in web search when it runs on the model provider's side, past the allowlist; empty if none.
	WebSearchTool string
	// InstructionsFile is the tool's global instructions file, slash-separated and relative to the tools dir.
	InstructionsFile string
	// InstructionsContainerPath is the container-side mount target for a per-run instructions snapshot.
	InstructionsContainerPath string
}

// StateFile is a file in the tool's state dir.
type StateFile struct {
	Path    string
	Content string
}

// SupportsMarketplaces reports whether t has a MarketplacesScript.
func (t Tool) SupportsMarketplaces() bool {
	return t.Build.MarketplacesScript != ""
}

// clone returns t with its slices copied, so a caller's change never reaches the registry.
func (t Tool) clone() Tool {
	t.Build = t.Build.clone()
	t.Runtime = t.Runtime.clone()
	return t
}

// clone returns b with its slices copied.
func (b Build) clone() Build {
	b.Install = b.Install.clone()
	b.AptPackages = slices.Clone(b.AptPackages)
	b.Extras = slices.Clone(b.Extras)
	b.PathDirs = slices.Clone(b.PathDirs)
	b.Env = slices.Clone(b.Env)
	b.HomeDirs = slices.Clone(b.HomeDirs)
	return b
}

// clone returns in with its slices copied.
func (in Install) clone() Install {
	in.Args = slices.Clone(in.Args)
	in.BuildArgs = slices.Clone(in.BuildArgs)
	in.After = slices.Clone(in.After)
	return in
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

// clone returns r with its slices copied.
func (r Runtime) clone() Runtime {
	r.StateDirs = slices.Clone(r.StateDirs)
	r.StateFiles = slices.Clone(r.StateFiles)
	r.Mounts = slices.Clone(r.Mounts)
	r.EphemeralDirs = slices.Clone(r.EphemeralDirs)
	r.AllowedHosts = slices.Clone(r.AllowedHosts)
	r.CredentialPresets = slices.Clone(r.CredentialPresets)
	return r
}
