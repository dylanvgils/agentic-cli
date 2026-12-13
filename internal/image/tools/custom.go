package tools

import (
	"errors"
	"maps"
	"path"
	"slices"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// FromConfig returns the Tool cfg defines; cfg must pass Validate.
func FromConfig(cfg agenticrc.Tool) Tool {
	t := Tool{
		Name:  cfg.Name,
		Build: customBuild(cfg),
		Runtime: Runtime{
			StateDirs:         stateDirNames(cfg.State),
			Mounts:            customMounts(cfg),
			EphemeralDirs:     []sandbox.EphemeralDir{TmpDir()},
			AllowedHosts:      slices.Clone(cfg.AllowedHosts),
			CredentialPresets: slices.Clone(cfg.CredentialPresets),
		},
	}

	if state, rel, ok := cfg.InstructionsState(); ok {
		t.Runtime.InstructionsFile = path.Join(cfg.Name, state.Name, rel)
		t.Runtime.InstructionsContainerPath = cfg.Instructions
	}
	return t
}

// SetFromConfig sets the Tool each of cfgs defines; cfgs must pass Validate.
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
	return Build{
		Install: Install{
			URL:      cfg.InstallURL,
			Checksum: cfg.InstallChecksum,
			Args:     slices.Clone(cfg.InstallArgs),
			AsUser:   cfg.InstallAsUser,
			After:    slices.Clone(cfg.InstallAfter),
		},
		AptPackages:    slices.Clone(cfg.AptPackages),
		Extras:         slices.Clone(cfg.Bases),
		Env:            sortedEnv(cfg.Env),
		HomeDirs:       slices.Clone(cfg.HomeDirs),
		VersionCommand: cfg.VersionCommand,
	}
}

// customMounts mounts the workspace and each state dir.
func customMounts(cfg agenticrc.Tool) []string {
	mounts := []string{
		sandbox.VolumeMount("$PWD", sandbox.WorkspaceContainerPath),
	}
	for _, state := range cfg.State {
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
