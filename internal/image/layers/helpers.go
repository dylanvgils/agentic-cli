package layers

import (
	"strings"

	df "github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
)

// apt steps around each install.
const (
	aptUpdate  = "apt-get update -yq"
	aptCleanup = "rm -rf /var/lib/apt/lists/*"
)

// PipefailShell makes RUN fail when any command in a pipeline fails.
func PipefailShell() df.Shell {
	return df.Shell{Cmd: []string{"/bin/bash", "-o", "pipefail", "-c"}}
}

// AptInstallRun builds a standard apt update → install --no-install-recommends → cleanup Run block.
func AptInstallRun(pkgs []string) df.Run {
	return df.Run{Blocks: []df.Block{
		{Lines: []string{aptUpdate}},
		{Lines: append([]string{"apt-get install -yq --no-install-recommends"}, pkgs...)},
		{Lines: []string{aptCleanup}},
	}}
}

// VersionCheckScript writes the version-check helper script for name that runs command.
func VersionCheckScript(name, command string) df.Heredoc {
	return df.Heredoc{
		Dest:  "/usr/local/bin/" + VersionScript(name),
		Lines: []string{"#!/bin/sh", command},
	}
}

// VersionScript returns the filename of name's version-check helper script.
func VersionScript(name string) string {
	return "agentic-version-" + name
}

// PrefixImage builds "image:tag", prefixed with registry when non-empty (e.g. "myregistry.example.com/node:24").
func PrefixImage(registry, image, tag string) string {
	ref := image + ":" + tag
	if registry == "" {
		return ref
	}
	return strings.TrimRight(registry, "/") + "/" + ref
}
