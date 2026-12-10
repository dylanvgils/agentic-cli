// Package pi defines Pi.
package pi

import (
	"net/http"
	"path/filepath"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/image/tool"
	"github.com/dylanvgils/agentic-cli/internal/infra/hostfs"
	"github.com/dylanvgils/agentic-cli/internal/infra/version"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

const (
	// name is Pi's command, image suffix and container user.
	name = "pi"

	// managedDir holds Pi's managed install, outside the ~/.pi/agent mount.
	managedDir = "/opt/pi"

	// latestVersionURL is the release metadata pi.dev/install.sh resolves for its managed install.
	latestVersionURL = "https://pi.dev/api/installer/releases/latest"

	// instructionsContainerPath is the container-side mount target for a per-run instructions snapshot.
	instructionsContainerPath = "$CONTAINER_HOME/.pi/agent/AGENTS.md"

	// instructionsFile is Pi's global AGENTS.md (~/.pi/agent/AGENTS.md), relative to the tools dir.
	instructionsFile = "pi/agent/AGENTS.md"
)

// New returns Pi, whose install script is checked against installChecksum.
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
			InstructionsFile:          instructionsFile,
			InstructionsContainerPath: instructionsContainerPath,
		},
	}
}

// build installs Pi as a managed install in managedDir.
func build(installChecksum string) tool.Build {
	return tool.Build{
		Install: tool.Install{
			URL:       "https://pi.dev/install.sh",
			Checksum:  installChecksum,
			BuildArgs: []tool.Env{{Key: "PI_CODING_AGENT_DIR", Value: managedDir}},
			After: []string{
				"ln -sf " + managedDir + "/bin/pi /usr/local/bin/pi",
				"rm -rf /root/.npm",
			},
		},
		AptPackages:    aptPackages(),
		Extras:         []string{"node"}, // runs on Node.js, installs Pi packages with npm
		Env:            []tool.Env{{Key: "PI_SKIP_VERSION_CHECK", Value: "1"}},
		HomeDirs:       []string{".pi/agent"},
		VersionCommand: "pi --version",
		LatestVersion:  latestVersion,
	}
}

// allowedHosts is the baseline egress allowlist; users add their model provider's hosts via allowed_hosts.
func allowedHosts() []string {
	return []string{
		"pi.dev", // model catalog refresh and docs
	}
}

// credentialPresets are the presets Pi uses.
func credentialPresets() []string {
	return []string{
		agenticrc.PresetAnthropic,
		agenticrc.PresetOpenAI,
		agenticrc.PresetOpenRouter,
	}
}

// aptPackages are the search tools Pi's grep and find use; Debian names fd's binary fdfind, which Pi also finds.
func aptPackages() []string {
	return []string{
		"ripgrep",
		"fd-find",
	}
}

func ephemeralDirs() []sandbox.EphemeralDir {
	return []sandbox.EphemeralDir{
		tool.TmpDir(),
		{Path: "$CONTAINER_HOME/.npm", Size: "1g"}, // npm cache for Pi packages
	}
}

func mounts() []string {
	return []string{
		sandbox.VolumeMount("$PWD", sandbox.WorkspaceContainerPath),
		tool.StateMount(name, "agent", "$CONTAINER_HOME/.pi/agent"),
	}
}

// latestVersion fetches the latest Pi version available upstream.
func latestVersion(client *http.Client) (string, error) {
	return version.FetchJSON(client, latestVersionURL)
}

func setup(toolHome string) error {
	dir := filepath.Join(toolHome, tool.ToolsDirName, name, "agent")
	return hostfs.Data.MkdirAll(dir)
}
