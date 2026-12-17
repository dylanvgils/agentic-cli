package tools

import (
	"errors"
	"maps"
	"path"
	"slices"

	"github.com/dylanvgils/agentic-cli/internal/config/agentichome"
	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// FromConfig returns the Tool cfg defines; cfg must pass Validate.
func FromConfig(cfg agenticrc.Tool) Tool {
	run := cfg.Run
	t := Tool{
		Name:           cfg.Name,
		DefinitionHash: agentichome.CustomToolHash(cfg),
		Build:          customBuild(cfg),
		Runtime: Runtime{
			StateDirs:         stateDirNames(run.State),
			Mounts:            customMounts(cfg),
			EphemeralDirs:     []sandbox.EphemeralDir{TmpDir()},
			AllowedHosts:      slices.Clone(run.AllowedHosts),
			CredentialPresets: slices.Clone(run.CredentialPresets),
		},
	}

	if state, rel, ok := cfg.InstructionsState(); ok {
		t.Runtime.InstructionsFile = path.Join(cfg.Name, state.Name, rel)
		t.Runtime.InstructionsContainerPath = run.Instructions
	}
	return t
}

// CheckRedefined returns an error if name is a built-in tool that rc defines too.
func (r *Registry) CheckRedefined(rc *agenticrc.Config, name string) error {
	if _, defined := rc.Tool(name); defined && r.builtin[name] {
		return redefinedError(name)
	}
	return nil
}

// SetFromConfig sets the valid tools cfgs define; its error names the built-in ones left out.
func (r *Registry) SetFromConfig(cfgs ...agenticrc.Tool) error {
	errs := make([]error, len(cfgs))
	for i, cfg := range cfgs {
		t := FromConfig(cfg)
		errs[i] = r.Set(t)
	}
	return errors.Join(errs...)
}

// customBuild returns what cfg's image needs.
func customBuild(cfg agenticrc.Tool) Build {
	install := cfg.Install
	build := cfg.Build
	return Build{
		Install: Install{
			URL:      install.URL,
			Checksum: install.Checksum,
			Args:     slices.Clone(install.Args),
			AsUser:   install.AsUser,
			After:    slices.Clone(install.After),
		},
		AptPackages:    slices.Clone(build.AptPackages),
		Extras:         slices.Clone(build.Bases),
		PathDirs:       homePaths(cfg.Name, install.PathDirs),
		Env:            sortedEnv(build.Env),
		HomeDirs:       slices.Clone(build.HomeDirs),
		VersionCommand: install.VersionCommand,
	}
}

// homePaths returns dirs as absolute paths in the home of tool's user.
func homePaths(tool string, dirs []string) []string {
	paths := make([]string, len(dirs))
	for i, dir := range dirs {
		paths[i] = path.Join("/home", tool, dir)
	}
	return paths
}

// customMounts mounts the workspace and each state dir.
func customMounts(cfg agenticrc.Tool) []string {
	mounts := []string{
		sandbox.VolumeMount("$PWD", sandbox.WorkspaceContainerPath),
	}
	for _, state := range cfg.Run.State {
		mounts = append(mounts, StateMount(cfg.Name, state.Name, state.Path))
	}
	return mounts
}

// stateDirNames returns the state dir names, in order.
func stateDirNames(states []agenticrc.ToolState) []string {
	names := make([]string, len(states))
	for i, state := range states {
		names[i] = state.Name
	}
	return names
}

// sortedEnv returns env sorted by key, so the generated Dockerfile is stable.
func sortedEnv(env map[string]string) []Env {
	keys := slices.Sorted(maps.Keys(env))
	out := make([]Env, len(keys))
	for i, key := range keys {
		out[i] = Env{Key: key, Value: env[key]}
	}
	return out
}
