package tools

import (
	"net/http"
	"path/filepath"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	df "github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
	"github.com/dylanvgils/agentic-cli/internal/infra/hostfs"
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

// opencodeCredentialPresets are the model provider presets OpenCode uses.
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

func opencodeStage(prevStage string, img ImageInfo) df.Stage {
	return df.NewStage(df.From{Image: prevStage, As: toolStage}).
		Add(pipefailShell).
		Add(createContainerUser(toolOpencode)...).
		Add(toolEntrypoint(toolOpencode, "", img)).
		Add(df.Arg{Key: "OPENCODE_INSTALL_CHECKSUM", Default: defaultChecksums.OpencodeInstall}).
		Add(installScriptRun(installScript{
			Tool:        toolOpencode,
			URL:         "https://opencode.ai/v2/install",
			ChecksumArg: "OPENCODE_INSTALL_CHECKSUM",
			Args:        []string{"--no-modify-path"},
			After: []df.Block{
				{Lines: []string{"mv /root/.opencode/bin/opencode /usr/local/bin/opencode"}},
				{Lines: []string{"rm -rf /root/.opencode"}},
			},
		})).
		Add(versionCheckScript(toolOpencode, "opencode --version")).
		Add(df.User{Name: toolOpencode}).
		Add(df.Env{Key: sandbox.ToolHomeEnv, Value: "/home/" + toolOpencode}).
		Add(df.Env{Key: "OPENCODE_DISABLE_AUTOUPDATE", Value: "true"}).
		Add(df.Workdir{Path: sandbox.WorkspaceContainerPath}).
		Add(proxyTrustLabel()).
		Add(df.Entrypoint{Cmd: []string{entrypointPath}}).
		Build()
}

// opencodeLatestVersion fetches the latest OpenCode version available upstream.
func opencodeLatestVersion(client *http.Client) (string, error) {
	return fetchJSONVersion(client, opencodeLatestVersionURL)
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
