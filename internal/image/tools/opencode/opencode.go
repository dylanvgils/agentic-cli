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
	// name is OpenCode's command.
	name = "opencode"

	// latestVersionURL is where opencode.ai/v2/install finds the latest version.
	latestVersionURL = "https://opencode.ai/update/api/latest/cli/npm"

	// instructionsContainerPath is where a run mounts its instructions.
	instructionsContainerPath = "$CONTAINER_HOME/.config/opencode/AGENTS.md"

	// instructionsFile is ~/.config/opencode/AGENTS.md, relative to the tools dir.
	instructionsFile = "opencode/config/AGENTS.md"
)

// New returns OpenCode; installChecksum pins its install script.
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

// allowedHosts is the baseline allowlist; users add their model providers via allowed_hosts.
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

// stateDirs are OpenCode's XDG dirs, each mounted from the tool's state.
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

// latestVersion fetches OpenCode's latest version.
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
