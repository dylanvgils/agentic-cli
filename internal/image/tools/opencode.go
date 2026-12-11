package tools

import (
	"net/http"
	"path/filepath"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/infra/hostfs"
	"github.com/dylanvgils/agentic-cli/internal/infra/version"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// opencodeLatestVersionURL is the endpoint opencode.ai/v2/install resolves the latest version from.
const opencodeLatestVersionURL = "https://opencode.ai/update/api/latest/cli/npm"

// opencodeInstructionsContainerPath is the container-side mount target for a per-run instructions snapshot.
const opencodeInstructionsContainerPath = "$CONTAINER_HOME/.config/opencode/AGENTS.md"

// opencodeInstructionsFile is OpenCode's global AGENTS.md (~/.config/opencode/AGENTS.md), relative to the tools dir.
const opencodeInstructionsFile = "opencode/config/AGENTS.md"

// opencodeAllowedHosts is the baseline allowlist; OpenCode is multi-provider, so users add their model-provider hosts via allowed_hosts.
var opencodeAllowedHosts = []string{
	"opencode.ai", // OpenCode auth, update checks and docs
}

// opencodeCredentialPresets are the presets OpenCode uses.
var opencodeCredentialPresets = []string{
	agenticrc.PresetAnthropic,
	agenticrc.PresetOpenAI,
	agenticrc.PresetOpenRouter,
}

func opencodeEphemeralDirs() []sandbox.EphemeralDir {
	return []sandbox.EphemeralDir{
		tmpEphemeralDir,
	}
}

func opencodeMounts() []string {
	return []string{
		sandbox.VolumeMount("$PWD", sandbox.WorkspaceContainerPath),
		toolStateMount(toolOpencode, "data", "$CONTAINER_HOME/.opencode"),
		toolStateMount(toolOpencode, "share", "$CONTAINER_HOME/.local/share/opencode"),
		toolStateMount(toolOpencode, "state", "$CONTAINER_HOME/.local/state/opencode"),
		toolStateMount(toolOpencode, "cache", "$CONTAINER_HOME/.cache/opencode"),
		toolStateMount(toolOpencode, "config", "$CONTAINER_HOME/.config/opencode"),
	}
}

func opencodeBuild() BuildConfig {
	return BuildConfig{
		Install: Install{
			URL:      "https://opencode.ai/v2/install",
			Checksum: defaultChecksums.OpencodeInstall,
			Args:     []string{"--no-modify-path"},
			After: []string{
				"mv /root/.opencode/bin/opencode /usr/local/bin/opencode",
				"rm -rf /root/.opencode",
			},
		},
		Env:            []Env{{Key: "OPENCODE_DISABLE_AUTOUPDATE", Value: "true"}},
		VersionCommand: "opencode --version",
		LatestVersion:  opencodeLatestVersion,
	}
}

// opencodeLatestVersion fetches the latest OpenCode version available upstream.
func opencodeLatestVersion(client *http.Client) (string, error) {
	return version.FetchJSON(client, opencodeLatestVersionURL)
}

func setupOpencode(toolHome string) error {
	for _, sub := range []string{"data", "share", "state", "cache", "config"} {
		dir := filepath.Join(toolHome, ToolsDirName, toolOpencode, sub)
		if err := hostfs.Data.MkdirAll(dir); err != nil {
			return err
		}
	}
	return nil
}
