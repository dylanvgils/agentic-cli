// Package copilot defines GitHub Copilot CLI.
package copilot

import (
	"net/http"
	"path/filepath"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/image/tool"
	"github.com/dylanvgils/agentic-cli/internal/infra/github"
	"github.com/dylanvgils/agentic-cli/internal/infra/hostfs"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

const (
	// name is Copilot CLI's command, image suffix and container user.
	name = "copilot"

	// releaseRepo is the GitHub repo the install script (gh.io/copilot-install) pulls releases from.
	releaseRepo = "github/copilot-cli"

	// instructionsContainerPath is the container-side mount target for a per-run instructions snapshot.
	instructionsContainerPath = "$CONTAINER_HOME/.copilot/copilot-instructions.md"

	// instructionsFile is Copilot CLI's global instructions file (~/.copilot/copilot-instructions.md), relative to the tools dir.
	instructionsFile = "copilot/copilot-instructions.md"
)

// New returns GitHub Copilot CLI, whose install script is checked against installChecksum.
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
			MarketplaceMount:          tool.MarketplaceMount,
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
		MarketplacesScript: "copilot-marketplaces.sh",
		LatestVersion:      latestVersion,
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

// latestVersion fetches the latest GitHub Copilot CLI version available upstream.
func latestVersion(client *http.Client) (string, error) {
	return github.LatestTag(client, releaseRepo)
}

func setup(toolHome string) error {
	dir := filepath.Join(toolHome, tool.ToolsDirName, name)
	return hostfs.Data.MkdirAll(dir)
}
