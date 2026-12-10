package tools

import (
	"fmt"
	"path"
	"slices"
	"strings"

	df "github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
	"github.com/dylanvgils/agentic-cli/internal/image/marketplace"
	"github.com/dylanvgils/agentic-cli/internal/image/tool"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// marketplacesVars are the values claude- and copilot-marketplaces.sh reference.
type marketplacesVars struct {
	Dir string
}

// entrypointHeader starts each tool's entrypoint script.
var entrypointHeader = df.Block{Lines: []string{"#!/usr/bin/env bash", "set -euo pipefail"}}

// buildToolStage renders t's image stage FROM prevStage: its user, entrypoint, verified install and environment.
func buildToolStage(t tool.Tool, prevStage string, img ImageInfo) df.Stage {
	name := t.Name
	b := t.Build
	home := "/home/" + name
	return df.NewStage(df.From{Image: prevStage, As: toolStage}).
		Add(pipefailShell).
		Add(createContainerUser(name)...).
		Add(aptInstructions(b.AptPackages)...).
		Add(toolEntrypoint(name, b.MarketplacesScript, img)).
		Add(userInstall(name, b)...).
		Add(homeDirsInstructions(home, b.HomeDirs)...).
		Add(envInstructions(home, b.Env)...).
		Add(df.Workdir{Path: sandbox.WorkspaceContainerPath}).
		Add(proxyTrustLabel()).
		Add(df.Entrypoint{Cmd: []string{entrypointPath}}).
		Build()
}

// aptInstructions installs pkgs; none without packages.
func aptInstructions(pkgs []string) []df.Instruction {
	if len(pkgs) == 0 {
		return nil
	}
	return []df.Instruction{aptInstallRun(pkgs)}
}

// userInstall runs the verified install, as the tool user when AsUser, and leaves the stage as the tool user.
func userInstall(name string, b tool.Build) []df.Instruction {
	user := df.User{Name: name}
	install := pathInstructions(b.PathDirs)
	install = append(install, installInstructions(name, b.Install)...)
	install = append(install, versionCheckScript(name, b.VersionCommand))
	if b.Install.AsUser {
		return append([]df.Instruction{user}, install...)
	}
	return append(install, user)
}

// pathInstructions prepends dirs to PATH.
func pathInstructions(dirs []string) []df.Instruction {
	instructions := make([]df.Instruction, len(dirs))
	for i, dir := range dirs {
		instructions[i] = df.Env{Key: "PATH", Value: dir + ":${PATH}"}
	}
	return instructions
}

// envInstructions sets the tool's home, then its own environment.
func envInstructions(home string, env []tool.Env) []df.Instruction {
	instructions := []df.Instruction{
		df.Env{Key: sandbox.ToolHomeEnv, Value: home},
	}
	for _, e := range env {
		instructions = append(instructions, df.Env{Key: e.Key, Value: e.Value})
	}
	return instructions
}

// installInstructions declares the install's build args, then runs its verified script.
func installInstructions(name string, in tool.Install) []df.Instruction {
	args := installArgs(name, in)
	run := installScriptRun(name, in)
	return append(args, run)
}

// installArgs declares the install script's checksum and the install's build args.
func installArgs(name string, in tool.Install) []df.Instruction {
	checksumArg := installChecksumArg(name)
	args := []df.Instruction{
		df.Arg{Key: checksumArg, Default: in.Checksum},
	}
	for _, arg := range in.BuildArgs {
		args = append(args, df.Arg{Key: arg.Key, Default: arg.Value})
	}
	return args
}

// installScriptRun installs name with its install script, verified against installChecksumArg; any failed step fails
// the build.
func installScriptRun(name string, in tool.Install) df.Run {
	script := "/tmp/" + name + "_install.sh"
	checksumArg := installChecksumArg(name)
	runArgs := append([]string{"bash", script}, in.Args...)
	run := strings.Join(runArgs, " ")

	blocks := []df.Block{
		{Comment: "Download install script", Lines: []string{
			"curl -fsSL " + in.URL + " -o " + script,
		}},
		{Comment: "Verify its checksum", Lines: []string{
			`if [ "${SKIP_INSTALL_CHECKSUM}" = "true" ]; then`,
			`echo "warning: skipping ` + name + ` install script checksum verification (--skip-install-checksum)" >&2;`,
			`else`,
			`echo "${` + checksumArg + `}  ` + script + `" | sha256sum -c --quiet - && echo "` + name + ` install script checksum verified OK";`,
			`fi`,
		}},
		{Comment: "Run it", Chain: true, Lines: []string{
			run,
			"rm " + script,
		}},
	}
	blocks = append(blocks, lineBlocks(in.After)...)
	blocks = append(blocks, df.Block{Comment: "Check " + name + " is installed", Lines: []string{"command -v " + name}})

	return df.Run{Blocks: blocks}
}

// installChecksumArg names the build arg holding name's install script checksum.
func installChecksumArg(name string) string {
	return strings.ToUpper(name) + "_INSTALL_CHECKSUM"
}

// lineBlocks puts each line in its own block.
func lineBlocks(lines []string) []df.Block {
	blocks := make([]df.Block, len(lines))
	for i, line := range lines {
		blocks[i] = df.Block{Lines: []string{line}}
	}
	return blocks
}

// homeDirsInstructions creates dirs in home; none without dirs.
func homeDirsInstructions(home string, dirs []string) []df.Instruction {
	if len(dirs) == 0 {
		return nil
	}
	paths := make([]string, len(dirs))
	for i, dir := range dirs {
		paths[i] = path.Join(home, dir)
	}
	mkdir := df.Run{Command: "mkdir -p " + strings.Join(paths, " ")}
	return []df.Instruction{mkdir}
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

// defaultMarketplacesVars returns the marketplacesVars the images bake in.
func defaultMarketplacesVars() marketplacesVars {
	return marketplacesVars{Dir: marketplace.MarketplacesDirName}
}
