package toolimage

import (
	df "github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
)

// pipefailShell makes RUN fail when any command in a pipeline fails.
var pipefailShell = df.Shell{Cmd: []string{"/bin/bash", "-o", "pipefail", "-c"}}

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
