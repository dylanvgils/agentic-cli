// Package claude defines Claude Code.
package claude

import (
	"net/http"
	"os"
	"path/filepath"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/image/tool"
	"github.com/dylanvgils/agentic-cli/internal/infra/hostfs"
	"github.com/dylanvgils/agentic-cli/internal/infra/version"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

const (
	// name is Claude Code's command, image suffix and container user.
	name = "claude"

	// latestVersionURL is the URL claude.ai/install.sh resolves before picking a binary, matching what the install fetches.
	latestVersionURL = "https://downloads.claude.ai/claude-code-releases/latest"

	// instructionsContainerPath is the container-side mount target for a per-run instructions snapshot.
	instructionsContainerPath = "$CONTAINER_HOME/.claude/CLAUDE.md"

	// instructionsFile is Claude Code's global CLAUDE.md (~/.claude/CLAUDE.md), relative to the tools dir.
	instructionsFile = "claude/data/CLAUDE.md"
)

// New returns Claude Code, whose install script is checked against installChecksum.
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
			WebSearchTool:             "WebSearch",
			MarketplaceMount:          tool.MarketplaceMount,
			InstructionsFile:          instructionsFile,
			InstructionsContainerPath: instructionsContainerPath,
		},
	}
}

func build(installChecksum string) tool.Build {
	return tool.Build{
		Install: tool.Install{
			URL:      "https://claude.ai/install.sh",
			Checksum: installChecksum,
			AsUser:   true,
		},
		PathDirs:           []string{"/home/claude/.local/bin"},
		Env:                []tool.Env{{Key: "DISABLE_AUTOUPDATER", Value: "1"}},
		HomeDirs:           []string{".claude"},
		VersionCommand:     "claude --version",
		MarketplacesScript: "claude-marketplaces.sh",
		LatestVersion:      latestVersion,
	}
}

// allowedHosts is the baseline egress allowlist; users add more via allowed_hosts.
func allowedHosts() []string {
	return []string{
		".anthropic.com", // Claude API and telemetry subdomains (e.g. api.anthropic.com, statsig.anthropic.com)
		".claude.ai",     // installer and asset downloads (e.g. downloads.claude.ai)
		".claude.com",    // OAuth/login flow and Claude Code docs (code.claude.com)
	}
}

// credentialPresets are the presets Claude Code uses.
func credentialPresets() []string {
	return []string{
		agenticrc.PresetAnthropic,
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
		tool.StateMount(name, "data", "$CONTAINER_HOME/.claude"),
		tool.StateMount(name, ".claude.json", "$CONTAINER_HOME/.claude.json"),
	}
}

// latestVersion fetches the latest Claude Code version available upstream.
func latestVersion(client *http.Client) (string, error) {
	return version.FetchText(client, latestVersionURL)
}

func setup(toolHome string) error {
	dataDir := filepath.Join(toolHome, tool.ToolsDirName, name, "data")
	if err := hostfs.Data.MkdirAll(dataDir); err != nil {
		return err
	}

	jsonPath := filepath.Join(toolHome, tool.ToolsDirName, name, ".claude.json")
	if _, err := os.Stat(jsonPath); os.IsNotExist(err) {
		return hostfs.Data.WriteFile(jsonPath, []byte("{}"))
	}

	return nil
}
