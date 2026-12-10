package tools

import (
	"path"
	"strings"

	df "github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// buildToolStage renders tool's stage FROM prevStage.
func buildToolStage(tool, prevStage string, b BuildConfig, img ImageInfo) df.Stage {
	home := "/home/" + tool
	return df.NewStage(df.From{Image: prevStage, As: toolStage}).
		Add(pipefailShell).
		Add(createContainerUser(tool)...).
		Add(aptInstructions(b.AptPackages)...).
		Add(toolEntrypoint(tool, b.MarketplacesScript, img)).
		Add(userInstall(tool, b)...).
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

// userInstall installs as AsUser says, then ends as the tool user.
func userInstall(tool string, b BuildConfig) []df.Instruction {
	user := df.User{Name: tool}
	install := pathInstructions(b.PathDirs)
	install = append(install, installInstructions(tool, b.Install)...)
	install = append(install, versionCheckScript(tool, b.VersionCommand))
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
