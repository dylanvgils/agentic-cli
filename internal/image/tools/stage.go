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

// userInstall runs the verified install, as the tool user when AsUser, and leaves the stage as the tool user.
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

// homeDirsInstructions creates dirs in home, as the user it runs as; none without dirs.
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
