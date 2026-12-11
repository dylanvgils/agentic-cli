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

// buildToolStage renders t's stage FROM prevStage.
func buildToolStage(t tool.Tool, prevStage string, img ImageInfo) df.Stage {
	name := t.Name
	build := t.Build
	home := "/home/" + name
	return df.NewStage(df.From{Image: prevStage, As: toolStage}).
		Add(pipefailShell).
		Add(createContainerUser(name)...).
		Add(aptInstructions(build.AptPackages)...).
		Add(toolEntrypoint(name, build.MarketplacesScript, img)).
		Add(userInstall(name, build)...).
		Add(homeDirsInstructions(home, build.HomeDirs)...).
		Add(envInstructions(home, build.Env)...).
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

// userInstall installs as AsUser says, then ends as the tool user.
func userInstall(tool string, build BuildConfig) []df.Instruction {
	user := df.User{Name: tool}
	install := pathInstructions(build.PathDirs)
	install = append(install, installInstructions(tool, build.Install)...)
	install = append(install, versionCheckScript(tool, build.VersionCommand))
	if build.Install.AsUser {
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
func envInstructions(home string, env []Env) []df.Instruction {
	instructions := []df.Instruction{
		df.Env{Key: sandbox.ToolHomeEnv, Value: home},
	}
	for _, e := range env {
		instructions = append(instructions, df.Env{Key: e.Key, Value: e.Value})
	}
	return instructions
}

// installInstructions returns the install's ARGs, then its RUN.
func installInstructions(tool string, in Install) []df.Instruction {
	args := installArgs(tool, in)
	run := installScriptRun(tool, in)
	return append(args, run)
}

// installArgs declares the checksum and build ARGs.
func installArgs(tool string, in Install) []df.Instruction {
	checksumArg := installChecksumArg(tool)
	args := []df.Instruction{
		df.Arg{Key: checksumArg, Default: in.Checksum},
	}
	for _, arg := range in.BuildArgs {
		args = append(args, df.Arg{Key: arg.Key, Default: arg.Value})
	}
	return args
}

// installScriptRun downloads, verifies and runs tool's install script.
func installScriptRun(tool string, in Install) df.Run {
	script := "/tmp/" + tool + "_install.sh"
	checksumArg := installChecksumArg(tool)
	runArgs := append([]string{"bash", script}, in.Args...)
	run := strings.Join(runArgs, " ")

	blocks := []df.Block{
		{Comment: "Download install script", Lines: []string{
			"curl -fsSL " + in.URL + " -o " + script,
		}},
		{Comment: "Verify its checksum", Lines: []string{
			`if [ "${SKIP_INSTALL_CHECKSUM}" = "true" ]; then`,
			`echo "warning: skipping ` + tool + ` install script checksum verification (--skip-install-checksum)" >&2;`,
			`else`,
			`echo "${` + checksumArg + `}  ` + script + `" | sha256sum -c --quiet - && echo "` + tool + ` install script checksum verified OK";`,
			`fi`,
		}},
		{Comment: "Run it", Chain: true, Lines: []string{
			run,
			"rm " + script,
		}},
	}
	blocks = append(blocks, lineBlocks(in.After)...)
	blocks = append(blocks, df.Block{Comment: "Check " + tool + " is installed", Lines: []string{"command -v " + tool}})

	return df.Run{Blocks: blocks}
}

// installChecksumArg names tool's install checksum ARG.
func installChecksumArg(tool string) string {
	return strings.ToUpper(tool) + "_INSTALL_CHECKSUM"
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
