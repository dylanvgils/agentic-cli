// Package copilot defines GitHub Copilot CLI.
package copilot

import (
	_ "embed" // for marketplaceCommands

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/infra/version"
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
	instructionsFile = "copilot/data/copilot-instructions.md"
)

// marketplaceCommands are the commands tools.MarketplacesScript calls.
//
//go:embed marketplaces.sh
var marketplaceCommands string

// New returns GitHub Copilot CLI; installChecksum pins its install script.
func New(installChecksum string) tools.Tool {
	return tools.Tool{
		Name:  name,
		Build: build(installChecksum),
		Runtime: tools.Runtime{
			StateDirs:                 []string{"data"},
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
			URL:      "https://gh.io/copilot-install",
			Checksum: installChecksum,
		},
		Env:                []tools.Env{{Key: "COPILOT_AUTO_UPDATE", Value: "false"}},
		HomeDirs:           []string{".copilot"},
		VersionCommand:     "copilot --version",
		MarketplacesScript: tools.MarketplacesScript(marketplaceCommands),
		LatestVersion: version.Source{
			Format:   version.FormatGitHub,
			Location: releaseRepo,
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
		tools.TmpDir(),
		{Path: "$CONTAINER_HOME/.cache", Size: "1g"},
	}
}

func mounts() []string {
	return []string{
		sandbox.VolumeMount("$PWD", sandbox.WorkspaceContainerPath),
		tools.StateMount(name, "data", "$CONTAINER_HOME/.copilot"),
	}
}
