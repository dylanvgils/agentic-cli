package tools

import (
	"net/http"
	"os"
	"path/filepath"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/infra/hostfs"
	"github.com/dylanvgils/agentic-cli/internal/infra/version"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// claudeLatestVersionURL is the URL claude.ai/install.sh resolves before picking a binary, matching what the install step below fetches.
const claudeLatestVersionURL = "https://downloads.claude.ai/claude-code-releases/latest"

// claudeInstructionsContainerPath is the container-side mount target for a per-run instructions snapshot.
const claudeInstructionsContainerPath = "$CONTAINER_HOME/.claude/CLAUDE.md"

// claudeInstructionsFile is Claude Code's global CLAUDE.md (~/.claude/CLAUDE.md), relative to the tools dir.
const claudeInstructionsFile = "claude/data/CLAUDE.md"

// claudeAllowedHosts is the baseline egress allowlist for Claude Code; users add more via allowed_hosts.
var claudeAllowedHosts = []string{
	".anthropic.com", // Claude API and telemetry subdomains (e.g. api.anthropic.com, statsig.anthropic.com)
	".claude.ai",     // installer and asset downloads (e.g. downloads.claude.ai)
	".claude.com",    // OAuth/login flow and Claude Code docs (code.claude.com)
}

// claudeCredentialPresets are the presets Claude Code uses.
var claudeCredentialPresets = []string{
	agenticrc.PresetAnthropic,
}

func claudeEphemeralDirs() []sandbox.EphemeralDir {
	return []sandbox.EphemeralDir{
		tmpEphemeralDir,
	}
}

func claudeMounts() []string {
	return []string{
		sandbox.VolumeMount("$PWD", sandbox.WorkspaceContainerPath),
		toolStateMount(toolClaude, "data", "$CONTAINER_HOME/.claude"),
		toolStateMount(toolClaude, ".claude.json", "$CONTAINER_HOME/.claude.json"),
	}
}

func claudeBuild() BuildConfig {
	return BuildConfig{
		Install: Install{
			URL:      "https://claude.ai/install.sh",
			Checksum: defaultChecksums.ClaudeInstall,
			AsUser:   true,
		},
		PathDirs:           []string{"/home/claude/.local/bin"},
		Env:                []Env{{Key: "DISABLE_AUTOUPDATER", Value: "1"}},
		HomeDirs:           []string{".claude"},
		VersionCommand:     "claude --version",
		MarketplacesScript: "claude-marketplaces.sh",
		LatestVersion:      claudeLatestVersion,
	}
}

// claudeLatestVersion fetches the latest Claude Code version available upstream.
func claudeLatestVersion(client *http.Client) (string, error) {
	return version.FetchText(client, claudeLatestVersionURL)
}

func setupClaude(toolHome string) error {
	dataDir := filepath.Join(toolHome, ToolsDirName, toolClaude, "data")
	if err := hostfs.Data.MkdirAll(dataDir); err != nil {
		return err
	}

	jsonPath := filepath.Join(toolHome, ToolsDirName, toolClaude, ".claude.json")
	if _, err := os.Stat(jsonPath); os.IsNotExist(err) {
		return hostfs.Data.WriteFile(jsonPath, []byte("{}"))
	}

	return nil
}
