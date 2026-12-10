package tools

import (
	"net/http"
	"path/filepath"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	df "github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
	"github.com/dylanvgils/agentic-cli/internal/infra/hostfs"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// piLatestVersionURL is the release metadata pi.dev/install.sh resolves for its managed install.
const piLatestVersionURL = "https://pi.dev/api/installer/releases/latest"

// piManagedDir holds Pi's managed install, outside the ~/.pi/agent mount.
const piManagedDir = "/opt/pi"

// piInstructionsContainerPath is the container-side mount target for a per-run instructions snapshot.
const piInstructionsContainerPath = "$CONTAINER_HOME/.pi/agent/AGENTS.md"

// piInstructionsFile is Pi's global AGENTS.md (~/.pi/agent/AGENTS.md), relative to the tools dir.
const piInstructionsFile = "pi/agent/AGENTS.md"

// piAllowedHosts is the baseline egress allowlist for Pi; users add their model provider's hosts via allowed_hosts.
var piAllowedHosts = []string{
	"pi.dev", // model catalog refresh and docs
}

// piCredentialPresets are the presets Pi uses.
var piCredentialPresets = []string{
	agenticrc.PresetAnthropic,
	agenticrc.PresetOpenAI,
	agenticrc.PresetOpenRouter,
}

// piAptPackages are the search tools Pi's grep and find use; Debian names fd's binary fdfind, which Pi also finds.
var piAptPackages = []string{
	"ripgrep",
	"fd-find",
}

func piEphemeralDirs() []sandbox.EphemeralDir {
	return []sandbox.EphemeralDir{
		tmpEphemeralDir,
		{Path: "$CONTAINER_HOME/.npm", Size: "1g"}, // npm cache for Pi packages
	}
}

func piMounts() []string {
	return []string{
		sandbox.VolumeMount("$PWD", sandbox.WorkspaceContainerPath),
		toolStateMount(toolPi, "agent", "$CONTAINER_HOME/.pi/agent"),
	}
}

// piStage installs Pi as a managed install in piManagedDir.
func piStage(prevStage string, img ImageInfo) df.Stage {
	return df.NewStage(df.From{Image: prevStage, As: toolStage}).
		Add(pipefailShell).
		Add(createContainerUser(toolPi)...).
		Add(aptInstallRun(piAptPackages)).
		Add(toolEntrypoint(toolPi, noMarketplaces, img)).
		Add(df.Arg{Key: "PI_INSTALL_CHECKSUM", Default: defaultChecksums.PiInstall}).
		Add(df.Arg{Key: "PI_CODING_AGENT_DIR", Default: piManagedDir}).
		Add(installScriptRun(installScript{
			Tool:        toolPi,
			URL:         "https://pi.dev/install.sh",
			ChecksumArg: "PI_INSTALL_CHECKSUM",
			After: []df.Block{
				{Lines: []string{"ln -sf " + piManagedDir + "/bin/pi /usr/local/bin/pi"}},
				{Lines: []string{"rm -rf /root/.npm"}},
			},
		})).
		Add(versionCheckScript(toolPi, "pi --version")).
		Add(df.User{Name: toolPi}).
		Add(df.Run{Command: "mkdir -p /home/pi/.pi/agent"}).
		Add(df.Env{Key: sandbox.ToolHomeEnv, Value: "/home/" + toolPi}).
		Add(df.Env{Key: "PI_SKIP_VERSION_CHECK", Value: "1"}).
		Add(df.Workdir{Path: sandbox.WorkspaceContainerPath}).
		Add(proxyTrustLabel()).
		Add(df.Entrypoint{Cmd: []string{entrypointPath}}).
		Build()
}

// piLatestVersion fetches the latest Pi version available upstream.
func piLatestVersion(client *http.Client) (string, error) {
	return fetchJSONVersion(client, piLatestVersionURL)
}

func setupPi(toolHome string) error {
	dir := filepath.Join(toolHome, ToolsDirName, toolPi, "agent")
	return hostfs.Data.MkdirAll(dir)
}
