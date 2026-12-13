// Package pi defines Pi.
package pi

import (
	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/infra/version"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

const (
	// name is Pi's command.
	name = "pi"

	// managedDir holds Pi's managed install, outside the ~/.pi/agent mount.
	managedDir = "/opt/pi"

	// latestVersionURL is the release metadata pi.dev/install.sh reads.
	latestVersionURL = "https://pi.dev/api/installer/releases/latest"

	// instructionsContainerPath is where a run mounts its instructions.
	instructionsContainerPath = "$CONTAINER_HOME/.pi/agent/AGENTS.md"

	// instructionsFile is ~/.pi/agent/AGENTS.md, relative to the tools dir.
	instructionsFile = "pi/agent/AGENTS.md"
)

// New returns Pi; installChecksum pins its install script.
func New(installChecksum string) tools.Tool {
	return tools.Tool{
		Name:  name,
		Build: build(installChecksum),
		Runtime: tools.Runtime{
			StateDirs:                 []string{"agent"},
			Mounts:                    mounts(),
			EphemeralDirs:             ephemeralDirs(),
			AllowedHosts:              allowedHosts(),
			CredentialPresets:         credentialPresets(),
			InstructionsFile:          instructionsFile,
			InstructionsContainerPath: instructionsContainerPath,
		},
	}
}

// build installs Pi as a managed install in managedDir.
func build(installChecksum string) tools.Build {
	return tools.Build{
		Install: tools.Install{
			URL:       "https://pi.dev/install.sh",
			Checksum:  installChecksum,
			BuildArgs: []tools.Env{{Key: "PI_CODING_AGENT_DIR", Value: managedDir}},
			After: []string{
				"ln -sf " + managedDir + "/bin/pi /usr/local/bin/pi",
				"rm -rf /root/.npm",
			},
		},
		AptPackages:    aptPackages(),
		Extras:         []string{"node"}, // runs on Node.js, installs Pi packages with npm
		Env:            []tools.Env{{Key: "PI_SKIP_VERSION_CHECK", Value: "1"}},
		HomeDirs:       []string{".pi/agent"},
		VersionCommand: "pi --version",
		LatestVersion: version.Source{
			Format:   version.FormatJSON,
			Location: latestVersionURL,
		},
	}
}

// allowedHosts is the baseline egress allowlist; users add more via allowed_hosts.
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

// aptPackages are the search tools Pi uses; Pi also finds Debian's fdfind.
func aptPackages() []string {
	return []string{
		"ripgrep",
		"fd-find",
	}
}

func ephemeralDirs() []sandbox.EphemeralDir {
	return []sandbox.EphemeralDir{
		tools.TmpDir(),
		{Path: "$CONTAINER_HOME/.npm", Size: "1g"}, // npm cache for Pi packages
	}
}

func mounts() []string {
	return []string{
		sandbox.VolumeMount("$PWD", sandbox.WorkspaceContainerPath),
		tools.StateMount(name, "agent", "$CONTAINER_HOME/.pi/agent"),
	}
}
