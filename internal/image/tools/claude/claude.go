// Package claude defines Claude Code.
package claude

import (
	_ "embed" // for marketplaceCommands

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/infra/version"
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

// marketplaceCommands are the commands tools.MarketplacesScript calls.
//
//go:embed marketplaces.sh
var marketplaceCommands string

// New returns Claude Code; installChecksum pins its install script.
func New(installChecksum string) tools.Tool {
	return tools.Tool{
		Name:  name,
		Build: build(installChecksum),
		Runtime: tools.Runtime{
			StateDirs:                 []string{"data"},
			StateFiles:                []tools.StateFile{{Path: ".claude.json", Content: "{}"}},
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

func build(installChecksum string) tools.Build {
	return tools.Build{
		Install: tools.Install{
			URL:      "https://claude.ai/install.sh",
			Checksum: installChecksum,
			AsUser:   true,
		},
		PathDirs:           []string{"/home/claude/.local/bin"},
		Env:                []tools.Env{{Key: "DISABLE_AUTOUPDATER", Value: "1"}},
		HomeDirs:           []string{".claude"},
		VersionCommand:     "claude --version",
		MarketplacesScript: tools.MarketplacesScript(marketplaceCommands),
		LatestVersion: version.Source{
			Format:   version.FormatText,
			Location: latestVersionURL,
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
		tools.TmpDir(),
	}
}

func mounts() []string {
	return []string{
		sandbox.VolumeMount("$PWD", sandbox.WorkspaceContainerPath),
		tools.StateMount(name, "data", "$CONTAINER_HOME/.claude"),
		tools.StateMount(name, ".claude.json", "$CONTAINER_HOME/.claude.json"),
	}
}
