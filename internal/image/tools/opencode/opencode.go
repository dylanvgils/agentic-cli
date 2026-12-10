// Package opencode defines OpenCode.
package opencode

import (
	"net/http"
	"path/filepath"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/image/tool"
	"github.com/dylanvgils/agentic-cli/internal/infra/hostfs"
	"github.com/dylanvgils/agentic-cli/internal/infra/version"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

const (
	// name is OpenCode's command, image suffix and container user.
	name = "opencode"

	// latestVersionURL is the endpoint opencode.ai/v2/install resolves the latest version from.
	latestVersionURL = "https://opencode.ai/update/api/latest/cli/npm"

	// instructionsContainerPath is the container-side mount target for a per-run instructions snapshot.
	instructionsContainerPath = "$CONTAINER_HOME/.config/opencode/AGENTS.md"

	// instructionsFile is OpenCode's global AGENTS.md (~/.config/opencode/AGENTS.md), relative to the tools dir.
	instructionsFile = "opencode/config/AGENTS.md"
)

// New returns OpenCode, whose install script is checked against installChecksum.
func New(installChecksum string) tool.Tool {
	return tool.Tool{
		Name:  name,
		Build: build(installChecksum),
		Runtime: tool.Runtime{
			Setup:                     setup,
			Mounts:                    mounts,
			EphemeralDirs:             ephemeralDirs,
			AllowedHosts:              allowedHosts(),
			CredentialPresets:         credentialPresets(),
			InstructionsFile:          instructionsFile,
			InstructionsContainerPath: instructionsContainerPath,
		},
	}
}

func build(installChecksum string) tool.Build {
	return tool.Build{
		Install: tool.Install{
			URL:      "https://opencode.ai/v2/install",
			Checksum: installChecksum,
			Args:     []string{"--no-modify-path"},
			After: []string{
				"mv /root/.opencode/bin/opencode /usr/local/bin/opencode",
				"rm -rf /root/.opencode",
			},
		},
		Env:            []tool.Env{{Key: "OPENCODE_DISABLE_AUTOUPDATE", Value: "true"}},
		VersionCommand: "opencode --version",
		LatestVersion:  latestVersion,
	}
}

// allowedHosts is the baseline allowlist; OpenCode is multi-provider, so users add their model-provider hosts via allowed_hosts.
func allowedHosts() []string {
	return []string{
		"opencode.ai", // OpenCode auth, update checks and docs
	}
}

// credentialPresets are the presets OpenCode uses.
func credentialPresets() []string {
	return []string{
		agenticrc.PresetAnthropic,
		agenticrc.PresetOpenAI,
		agenticrc.PresetOpenRouter,
	}
}

// stateDirs are the XDG dirs OpenCode writes to, each mounted from its own dir under the tool's state.
func stateDirs() []string {
	return []string{
		"data",
		"share",
		"state",
		"cache",
		"config",
	}
}

func ephemeralDirs() []sandbox.EphemeralDir {
	return []sandbox.EphemeralDir{
		tool.TmpDir(),
	}
}

func mounts() []string {
	return []string{
		sandbox.VolumeMount("$PWD", sandbox.WorkspaceContainerPath),
		tool.StateMount(name, "data", "$CONTAINER_HOME/.opencode"),
		tool.StateMount(name, "share", "$CONTAINER_HOME/.local/share/opencode"),
		tool.StateMount(name, "state", "$CONTAINER_HOME/.local/state/opencode"),
		tool.StateMount(name, "cache", "$CONTAINER_HOME/.cache/opencode"),
		tool.StateMount(name, "config", "$CONTAINER_HOME/.config/opencode"),
	}
}

// latestVersion fetches the latest OpenCode version available upstream.
func latestVersion(client *http.Client) (string, error) {
	return version.FetchJSON(client, latestVersionURL)
}

func setup(toolHome string) error {
	for _, sub := range stateDirs() {
		dir := filepath.Join(toolHome, tool.ToolsDirName, name, sub)
		if err := hostfs.Data.MkdirAll(dir); err != nil {
			return err
		}
	}
	return nil
}
