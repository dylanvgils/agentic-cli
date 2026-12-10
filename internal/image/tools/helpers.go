package tools

import (
	"fmt"
	"path"
	"slices"
	"strings"

	df "github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
	"github.com/dylanvgils/agentic-cli/internal/image/marketplace"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// pipefailShell makes RUN fail when any command in a pipeline fails.
var pipefailShell = df.Shell{Cmd: []string{"/bin/bash", "-o", "pipefail", "-c"}}

// entrypointHeader starts each tool's entrypoint script.
var entrypointHeader = df.Block{Lines: []string{"#!/usr/bin/env bash", "set -euo pipefail"}}

// tmpEphemeralDir is the /tmp every tool writes to.
var tmpEphemeralDir = sandbox.EphemeralDir{Path: "/tmp", Size: "1g"}

// installScript is a tool's vendor install script, verified against the ChecksumArg build arg.
type installScript struct {
	Tool        string
	URL         string
	ChecksumArg string
	Args        []string   // passed to the script
	After       []df.Block // steps before the PATH check, e.g. moving the binary
}

// marketplacesVars are the values claude- and copilot-marketplaces.sh reference.
type marketplacesVars struct {
	Dir string
}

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

// installScriptRun installs s.Tool with its verified install script; any failed step fails the build.
func installScriptRun(s installScript) df.Run {
	script := "/tmp/" + s.Tool + "_install.sh"
	runArgs := append([]string{"bash", script}, s.Args...)
	run := strings.Join(runArgs, " ")

	blocks := []df.Block{
		{Comment: "Download install script", Lines: []string{
			"curl -fsSL " + s.URL + " -o " + script,
		}},
		{Comment: "Verify its checksum", Lines: []string{
			`if [ "${SKIP_INSTALL_CHECKSUM}" = "true" ]; then`,
			`echo "warning: skipping ` + s.Tool + ` install script checksum verification (--skip-install-checksum)" >&2;`,
			`else`,
			`echo "${` + s.ChecksumArg + `}  ` + script + `" | sha256sum -c --quiet - && echo "` + s.Tool + ` install script checksum verified OK";`,
			`fi`,
		}},
		{Comment: "Run it", Chain: true, Lines: []string{
			run,
			"rm " + script,
		}},
	}
	blocks = append(blocks, s.After...)
	blocks = append(blocks, df.Block{Comment: "Check " + s.Tool + " is installed", Lines: []string{"command -v " + s.Tool}})

	return df.Run{Blocks: blocks}
}

// createContainerUser returns instructions to declare HOST_UID/HOST_GID, remove any user occupying HOST_UID, and create a fresh container user.
func createContainerUser(name string) []df.Instruction {
	return []df.Instruction{
		df.Arg{Key: "HOST_UID", Default: "1000"},
		df.Arg{Key: "HOST_GID", Default: "1000"},
		df.Run{Blocks: []df.Block{
			{
				Comment: "Remove conflicting user at HOST_UID",
				Lines: []string{
					`existing=$(getent passwd ${HOST_UID} | cut -d: -f1);`,
					fmt.Sprintf(`if [ -n "$existing" ] && [ "$existing" != %q ]; then`, name),
					`userdel -r "$existing" 2>/dev/null || true;`,
					`fi`,
				},
			},
			{Comment: "Create container user", Chain: true, Lines: []string{
				fmt.Sprintf(`groupadd -g ${HOST_GID} --non-unique %s`, name),
				fmt.Sprintf(`useradd -l -u ${HOST_UID} -g ${HOST_GID} -m -s /bin/bash --non-unique %s`, name),
			}},
		}},
	}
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

// defaultMarketplacesVars returns the marketplacesVars the images bake in.
func defaultMarketplacesVars() marketplacesVars {
	return marketplacesVars{Dir: marketplace.MarketplacesDirName}
}

// toolEntrypoint is a tool image's entrypoint script: it registers the mounted marketplaces through marketplacesScript
// (noMarketplaces for none), trusts the proxy CA, sets up integrations and runs tool.
func toolEntrypoint(tool, marketplacesScript string, img ImageInfo) df.Heredoc {
	header := []df.Block{entrypointHeader}
	if marketplacesScript != "" {
		vars := defaultMarketplacesVars()
		header = append(header, scriptBlock(marketplacesScript, vars))
	}
	return df.Heredoc{
		Dest: entrypointPath,
		Blocks: slices.Concat(
			header,
			trustBlocks(img),
			integrationBlocks(img),
			[]df.Block{
				{Lines: []string{"exec " + tool + ` "$@"`}},
			},
		),
	}
}
