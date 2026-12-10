package tools

import (
	"path"
	"strings"

	df "github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// buildToolStage renders tool's image stage FROM prevStage: its user, entrypoint, verified install and environment.
func buildToolStage(tool, prevStage string, b BuildConfig, img ImageInfo) df.Stage {
	home := "/home/" + tool
	stage := df.NewStage(df.From{Image: prevStage, As: toolStage}).
		Add(pipefailShell).
		Add(createContainerUser(tool)...)
	if len(b.AptPackages) > 0 {
		stage = stage.Add(aptInstallRun(b.AptPackages))
	}
	stage = stage.Add(toolEntrypoint(tool, b.MarketplacesScript, img))
	if b.Install.AsUser {
		stage = stage.Add(df.User{Name: tool})
	}
	for _, dir := range b.PathDirs {
		stage = stage.Add(df.Env{Key: "PATH", Value: dir + ":${PATH}"})
	}
	stage = stage.Add(installInstructions(tool, b.Install)...).
		Add(versionCheckScript(tool, b.VersionCommand))
	if !b.Install.AsUser {
		stage = stage.Add(df.User{Name: tool})
	}
	if len(b.HomeDirs) > 0 {
		stage = stage.Add(homeDirsRun(home, b.HomeDirs))
	}
	stage = stage.Add(df.Env{Key: sandbox.ToolHomeEnv, Value: home})
	for _, env := range b.Env {
		stage = stage.Add(df.Env{Key: env.Key, Value: env.Value})
	}
	return stage.Add(df.Workdir{Path: sandbox.WorkspaceContainerPath}).
		Add(proxyTrustLabel()).
		Add(df.Entrypoint{Cmd: []string{entrypointPath}}).
		Build()
}

// installInstructions declares the install's checksum and build args, then runs its verified script.
func installInstructions(tool string, in Install) []df.Instruction {
	checksumArg := strings.ToUpper(tool) + "_INSTALL_CHECKSUM"
	instructions := []df.Instruction{
		df.Arg{Key: checksumArg, Default: in.Checksum},
	}
	for _, arg := range in.BuildArgs {
		instructions = append(instructions, df.Arg{Key: arg.Key, Default: arg.Value})
	}

	after := make([]df.Block, len(in.After))
	for i, line := range in.After {
		after[i] = df.Block{Lines: []string{line}}
	}
	run := installScriptRun(installScript{
		Tool:        tool,
		URL:         in.URL,
		ChecksumArg: checksumArg,
		Args:        in.Args,
		After:       after,
	})
	return append(instructions, run)
}

// homeDirsRun creates dirs in home, as the user it runs as.
func homeDirsRun(home string, dirs []string) df.Run {
	paths := make([]string, len(dirs))
	for i, dir := range dirs {
		paths[i] = path.Join(home, dir)
	}
	return df.Run{Command: "mkdir -p " + strings.Join(paths, " ")}
}
