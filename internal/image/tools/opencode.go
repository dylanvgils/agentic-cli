package tools

import (
	"path"
	"path/filepath"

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

// opencodeStateDirs maps each dir OpenCode keeps under the tools dir to where it reads it in the container.
var opencodeStateDirs = []struct{ host, container string }{
	{"data", "$CONTAINER_HOME/.opencode"},
	{"share", "$CONTAINER_HOME/.local/share/opencode"},
	{"state", "$CONTAINER_HOME/.local/state/opencode"},
	{"cache", "$CONTAINER_HOME/.cache/opencode"},
	{"config", "$CONTAINER_HOME/.config/opencode"},
}

// opencodeMounts are OpenCode's baseline volume mounts: the workspace and its state dirs.
var opencodeMounts = opencodeStateMounts()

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
func opencodeLatestVersion() (string, error) {
	return fetchJSONVersion(opencodeLatestVersionURL)
}

func setupOpencode(toolHome string) error {
	for _, dir := range opencodeStateDirs {
		if err := hostfs.Data.MkdirAll(filepath.Join(toolHome, ToolsDirName, toolOpencode, dir.host)); err != nil {
			return err
		}
	}
	return nil
}

// opencodeStateMounts returns the workspace mount and a mount per state dir.
func opencodeStateMounts() []string {
	mounts := []string{sandbox.VolumeMount("$PWD", sandbox.WorkspaceContainerPath)}
	for _, dir := range opencodeStateDirs {
		mounts = append(mounts, sandbox.VolumeMount(path.Join(toolHomeVar, ToolsDirName, toolOpencode, dir.host), dir.container))
	}
	return mounts
}
