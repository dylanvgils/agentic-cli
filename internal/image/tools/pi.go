package tools

import (
	"net/http"
	"path/filepath"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/infra/hostfs"
	"github.com/dylanvgils/agentic-cli/internal/infra/version"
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

// piBuild installs Pi as a managed install in piManagedDir.
func piBuild() BuildConfig {
	return BuildConfig{
		Install: Install{
			URL:       "https://pi.dev/install.sh",
			Checksum:  defaultChecksums.PiInstall,
			BuildArgs: []Env{{Key: "PI_CODING_AGENT_DIR", Value: piManagedDir}},
			After: []string{
				"ln -sf " + piManagedDir + "/bin/pi /usr/local/bin/pi",
				"rm -rf /root/.npm",
			},
		},
		AptPackages:    piAptPackages,
		Extras:         []string{LayerNode}, // runs on Node.js, installs Pi packages with npm
		Env:            []Env{{Key: "PI_SKIP_VERSION_CHECK", Value: "1"}},
		HomeDirs:       []string{".pi/agent"},
		VersionCommand: "pi --version",
		LatestVersion:  piLatestVersion,
	}
}

// piLatestVersion fetches the latest Pi version available upstream.
func piLatestVersion(client *http.Client) (string, error) {
	return version.FetchJSON(client, piLatestVersionURL)
}

func setupPi(toolHome string) error {
	dir := filepath.Join(toolHome, ToolsDirName, toolPi, "agent")
	return hostfs.Data.MkdirAll(dir)
}
