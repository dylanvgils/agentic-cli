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

// Defined returns the built-in tool name, else rc's with its definition.
func (r *Registry) Defined(rc *agenticrc.Config, name string) (t Tool, defined *agenticrc.Tool, ok bool) {
	if t, ok := r.Builtin(name); ok {
		return t, nil, true
	}
	if cfg, ok := rc.Tool(name); ok {
		return FromConfig(cfg), &cfg, true
	}
	return Tool{}, nil, false
}

// ProjectImageName is ImageName, also for a tool only rc defines.
func (r *Registry) ProjectImageName(rc *agenticrc.Config, namespace, name string) (string, error) {
	if _, defined := rc.Tool(name); defined {
		return ImageName(namespace, name)
	}
	return r.ImageName(namespace, name)
}

// CheckRedefined returns an error if name is a built-in tool that rc defines too.
func (r *Registry) CheckRedefined(rc *agenticrc.Config, name string) error {
	_, builtin := r.builtin[name]
	if _, defined := rc.Tool(name); defined && builtin {
		return redefinedError(name)
	}
	return nil
}

// CheckAllRedefined returns an error for each built-in tool that rc defines too.
func (r *Registry) CheckAllRedefined(rc *agenticrc.Config) error {
	errs := make([]error, len(rc.Tools))
	for i, t := range rc.Tools {
		errs[i] = r.CheckRedefined(rc, t.Name)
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
