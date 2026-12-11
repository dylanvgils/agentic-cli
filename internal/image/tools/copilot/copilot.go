// Package copilot defines GitHub Copilot CLI.
package copilot

import (
	_ "embed" // for marketplacesScript

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/image/tool"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

const (
	// name is Copilot CLI's command.
	name = "copilot"

	// releaseRepo is the repo gh.io/copilot-install pulls releases from.
	releaseRepo = "github/copilot-cli"

	// instructionsContainerPath is where a run mounts its instructions.
	instructionsContainerPath = "$CONTAINER_HOME/.copilot/copilot-instructions.md"

	// instructionsFile is ~/.copilot/copilot-instructions.md, relative to the tools dir.
	instructionsFile = "copilot/copilot-instructions.md"
)

// marketplacesScript registers mounted marketplaces.
//
//go:embed marketplaces.sh
var marketplacesScript string

// New returns GitHub Copilot CLI; installChecksum pins its install script.
func New(installChecksum string) tool.Tool {
	return tool.Tool{
		Name:  name,
		Build: build(installChecksum),
		Runtime: tool.Runtime{
			Mounts:                    mounts(),
			EphemeralDirs:             ephemeralDirs(),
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
			URL:      "https://gh.io/copilot-install",
			Checksum: installChecksum,
		},
		Env:                []tool.Env{{Key: "COPILOT_AUTO_UPDATE", Value: "false"}},
		HomeDirs:           []string{".copilot"},
		VersionCommand:     "copilot --version",
		MarketplacesScript: marketplacesScript,
		LatestVersion: tool.LatestVersion{
			Format: tool.VersionGitHub,
			Source: releaseRepo,
		},
	}
}

// allowedHosts is the baseline egress allowlist; users add more via allowed_hosts.
func allowedHosts() []string {
	return []string{
		".githubcopilot.com", // Copilot API and subdomains (e.g. api.githubcopilot.com, telemetry.githubcopilot.com)
		"api.github.com",     // GitHub API used for authentication
		"docs.github.com",    // Copilot CLI docs
	}
}

// credentialPresets are the presets GitHub Copilot CLI uses.
func credentialPresets() []string {
	return []string{
		agenticrc.PresetCopilot,
	}
}

func ephemeralDirs() []sandbox.EphemeralDir {
	return []sandbox.EphemeralDir{
		tool.TmpDir(),
		{Path: "$CONTAINER_HOME/.cache", Size: "1g"},
	}
}

func mounts() []string {
	return []string{
		sandbox.VolumeMount("$PWD", sandbox.WorkspaceContainerPath),
		tool.StateMount(name, "", "$CONTAINER_HOME/.copilot"),
	}
}
