package tools

import (
	"path"
	"path/filepath"

	df "github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
	"github.com/dylanvgils/agentic-cli/internal/infra/hostfs"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// copilotReleaseRepo is the GitHub repo the install script (gh.io/copilot-install) pulls releases from.
const copilotReleaseRepo = "github/copilot-cli"

// copilotInstructionsContainerPath is the container-side mount target for a per-run instructions snapshot.
const copilotInstructionsContainerPath = "$CONTAINER_HOME/.copilot/copilot-instructions.md"

// copilotInstructionsFile is Copilot CLI's global instructions file (~/.copilot/copilot-instructions.md), relative to the tools dir.
const copilotInstructionsFile = "copilot/copilot-instructions.md"

// copilotAllowedHosts is the baseline egress allowlist for GitHub Copilot CLI; users add more via allowed_hosts.
var copilotAllowedHosts = []string{
	".githubcopilot.com", // Copilot API and subdomains (e.g. api.githubcopilot.com, telemetry.githubcopilot.com)
	"api.github.com",     // GitHub API used for authentication
	"docs.github.com",    // Copilot CLI docs
}

// copilotEphemeralDirs adds a cache dir to /tmp, as Copilot unpacks its runtime there.
var copilotEphemeralDirs = []sandbox.EphemeralDir{
	tmpEphemeralDir,
	{Path: "$CONTAINER_HOME/.cache", Size: "1g"},
}

// copilotMounts are Copilot CLI's baseline volume mounts.
var copilotMounts = []string{
	sandbox.VolumeMount("$PWD", sandbox.WorkspaceContainerPath),
	sandbox.VolumeMount(path.Join(toolHomeVar, ToolsDirName, toolCopilot), "$CONTAINER_HOME/.copilot"),
}

func copilotStage(prevStage string, img ImageInfo) df.Stage {
	return df.NewStage(df.From{Image: prevStage, As: toolStage}).
		Add(pipefailShell).
		Add(createContainerUser(toolCopilot)...).
		Add(df.Arg{Key: "COPILOT_INSTALL_CHECKSUM", Default: defaultChecksums.CopilotInstall}).
		Add(installScriptRun(installScript{
			Tool:        toolCopilot,
			URL:         "https://gh.io/copilot-install",
			ChecksumArg: "COPILOT_INSTALL_CHECKSUM",
		})).
		Add(versionCheckScript(toolCopilot, "copilot --version")).
		Add(toolEntrypoint(toolCopilot, "copilot-marketplaces.sh", img)).
		Add(df.Run{Command: "mkdir -p /home/copilot/.copilot"}).
		Add(df.User{Name: toolCopilot}).
		Add(df.Env{Key: sandbox.ToolHomeEnv, Value: "/home/" + toolCopilot}).
		Add(df.Env{Key: "COPILOT_AUTO_UPDATE", Value: "false"}).
		Add(df.Workdir{Path: sandbox.WorkspaceContainerPath}).
		Add(proxyTrustLabel()).
		Add(df.Entrypoint{Cmd: []string{entrypointPath}}).
		Build()
}

// copilotLatestVersion fetches the latest GitHub Copilot CLI version available upstream.
func copilotLatestVersion() (string, error) {
	return latestGithubTag(copilotReleaseRepo)
}

func setupCopilot(toolHome string) error {
	return hostfs.Data.MkdirAll(filepath.Join(toolHome, ToolsDirName, toolCopilot))
}
