// Package opencode defines OpenCode.
package opencode

import (
	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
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
func New(installChecksum string) tools.Tool {
	return tools.Tool{
		Name:  name,
		Build: build(installChecksum),
		Runtime: tools.Runtime{
			StateDirs:                 stateDirs(),
			Mounts:                    mounts(),
			EphemeralDirs:             ephemeralDirs(),
			AllowedHosts:              allowedHosts(),
			CredentialPresets:         credentialPresets(),
			InstructionsFile:          instructionsFile,
			InstructionsContainerPath: instructionsContainerPath,
		},
	}
}

func build(installChecksum string) tools.Build {
	return tools.Build{
		Install: tools.Install{
			URL:      "https://opencode.ai/v2/install",
			Checksum: installChecksum,
			Args:     []string{"--no-modify-path"},
			After: []string{
				"mv /root/.opencode/bin/opencode /usr/local/bin/opencode",
				"rm -rf /root/.opencode",
			},
		},
		Env:            []tools.Env{{Key: "OPENCODE_DISABLE_AUTOUPDATE", Value: "true"}},
		VersionCommand: "opencode --version",
		LatestVersion: version.Source{
			Format:   version.FormatJSON,
			Location: latestVersionURL,
		},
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
		tools.TmpDir(),
	}
}

func mounts() []string {
	return []string{
		sandbox.VolumeMount("$PWD", sandbox.WorkspaceContainerPath),
		tools.StateMount(name, "data", "$CONTAINER_HOME/.opencode"),
		tools.StateMount(name, "share", "$CONTAINER_HOME/.local/share/opencode"),
		tools.StateMount(name, "state", "$CONTAINER_HOME/.local/state/opencode"),
		tools.StateMount(name, "cache", "$CONTAINER_HOME/.cache/opencode"),
		tools.StateMount(name, "config", "$CONTAINER_HOME/.config/opencode"),
	}
}
