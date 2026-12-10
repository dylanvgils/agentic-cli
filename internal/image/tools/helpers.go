package tools

import (
	"path"

	df "github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
	"github.com/dylanvgils/agentic-cli/internal/image/marketplace"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// pipefailShell makes RUN fail when any command in a pipeline fails.
var pipefailShell = df.Shell{Cmd: []string{"/bin/bash", "-o", "pipefail", "-c"}}

// tmpEphemeralDir is the /tmp every tool writes to.
var tmpEphemeralDir = sandbox.EphemeralDir{Path: "/tmp", Size: "1g"}

// aptInstallRun builds a standard apt update → install --no-install-recommends → cleanup Run block.
func aptInstallRun(pkgs []string) df.Run {
	return df.Run{Blocks: []df.Block{
		{Lines: []string{aptUpdate}},
		{Lines: append([]string{"apt-get install -yq --no-install-recommends"}, pkgs...)},
		{Lines: []string{aptCleanup}},
	}}
}

// cacheBustInstructions declares CACHEBUST and references it in a no-op RUN, so --build-arg CACHEBUST=<value> busts the rest of the stage's cache.
func cacheBustInstructions() []df.Instruction {
	return []df.Instruction{
		df.Arg{Key: "CACHEBUST", Default: ""},
		df.Run{Command: `: "${CACHEBUST}"`},
	}
}

// skipInstallChecksumArg declares SKIP_INSTALL_CHECKSUM, so --build-arg SKIP_INSTALL_CHECKSUM=true bypasses installer script checksum verification for tools that check it.
func skipInstallChecksumArg() df.Instruction {
	return df.Arg{Key: "SKIP_INSTALL_CHECKSUM", Default: "false"}
}

// versionCheckScript writes the version-check helper script for tool that runs command.
func versionCheckScript(tool, command string) df.Heredoc {
	return df.Heredoc{
		Dest:  "/usr/local/bin/" + VersionScript(tool),
		Lines: []string{"#!/bin/sh", command},
	}
}

// toolStateMount mounts tool's state entry sub under $TOOL_HOME/tools/<tool> at containerPath; an empty sub mounts the
// whole tool dir.
func toolStateMount(tool, sub, containerPath string) string {
	hostPath := path.Join(toolHomeVar, ToolsDirName, tool, sub)
	return sandbox.VolumeMount(hostPath, containerPath)
}

// marketplaceMount mounts a synced marketplace clone read-only under $CONTAINER_HOME/marketplaces, outside any tool's own state tree.
func marketplaceMount(name, url string) string {
	cloneDir := marketplace.CloneDirName(url)
	hostPath := path.Join(toolHomeVar, marketplace.MarketplacesDirName, cloneDir)
	containerPath := path.Join("$CONTAINER_HOME", marketplace.MarketplacesDirName, name)
	return sandbox.VolumeMount(hostPath, containerPath, sandbox.VolumeOptions{ReadOnly: true})
}
