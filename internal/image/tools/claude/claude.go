// Package claude defines Claude Code.
package claude

import (
	_ "embed" // for marketplacesScript

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/image/tool"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

const (
	// name is Claude Code's command.
	name = "claude"

	// latestVersionURL is the release claude.ai/install.sh installs.
	latestVersionURL = "https://downloads.claude.ai/claude-code-releases/latest"

	// instructionsContainerPath is where a run mounts its instructions.
	instructionsContainerPath = "$CONTAINER_HOME/.claude/CLAUDE.md"

	// instructionsFile is ~/.claude/CLAUDE.md, relative to the tools dir.
	instructionsFile = "claude/data/CLAUDE.md"
)

// marketplacesScript registers mounted marketplaces.
//
//go:embed marketplaces.sh
var marketplacesScript string

// New returns Claude Code; installChecksum pins its install script.
func New(installChecksum string) tool.Tool {
	return tool.Tool{
		Name:  name,
		Build: build(installChecksum),
		Runtime: tool.Runtime{
			StateDirs:                 []string{"data"},
			StateFiles:                []tool.StateFile{{Path: ".claude.json", Content: "{}"}},
			Mounts:                    mounts(),
			EphemeralDirs:             ephemeralDirs(),
			AllowedHosts:              allowedHosts(),
			CredentialPresets:         credentialPresets(),
			WebSearchTool:             "WebSearch",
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
		MarketplacesScript: marketplacesScript,
		LatestVersion: tool.LatestVersion{
			Format: tool.VersionText,
			Source: latestVersionURL,
		},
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
