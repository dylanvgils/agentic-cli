package agentichome

import (
	"fmt"
	"slices"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
)

// SettingsApprover approves a layer's changed settings.
type SettingsApprover interface {
	ApproveSettings(layer agenticrc.Layer, changed []agenticrc.GuardedSetting) error
}

// Approved is a project's config once CheckSettings approved it for a phase; only CheckSettings builds one.
type Approved struct {
	project agenticrc.Project
}

// Project returns the approved project.
func (a Approved) Project() agenticrc.Project {
	return a.project
}

// Config returns the approved merged config.
func (a Approved) Config() *agenticrc.Config {
	return a.project.Config
}

// Layers returns the approved config files.
func (a Approved) Layers() []agenticrc.Layer {
	return a.project.Layers
}

// CheckSettings records changed phase settings, also of removed files, once approved.
func CheckSettings(project agenticrc.Project, toolHome string, phase agenticrc.Phase, approver SettingsApprover) (Approved, error) {
	state, err := LoadState(toolHome)
	if err != nil {
		return Approved{}, fmt.Errorf("load trust state: %w", err)
	}

	for _, layer := range project.Layers {
		if err := checkLayer(state, layer, toolHome, phase, approver); err != nil {
			return Approved{}, err
		}
	}

	for _, dir := range project.BareDirs {
		bare := agenticrc.Layer{
			Path:   agenticrc.ToolsPath(dir),
			Config: &agenticrc.Config{},
		}
		if err := checkLayer(state, bare, toolHome, phase, approver); err != nil {
			return Approved{}, err
		}
	}

	return Approved{project: project}, nil
}

// checkLayer has approver confirm layer's changed phase settings and records them; a no-op when none changed.
func checkLayer(state *State, layer agenticrc.Layer, toolHome string, phase agenticrc.Phase, approver SettingsApprover) error {
	approved := state.ApprovedSettingsOf(layer.Path)
	changed := layer.ChangedSettings(approved, phase)
	if len(changed) == 0 {
		return nil
	}

	asked := layer
	asked.Removed = removedFile(layer, changed)
	if err := approver.ApproveSettings(asked, changed); err != nil {
		return err
	}

	records := layer.RecordsAfterApproval(approved, phase)
	if err := state.SaveApprovals(layer.Path, records, toolHome); err != nil {
		return fmt.Errorf("save settings approval: %w", err)
	}

	return nil
}

// removedFile returns the config file or tools dir gone from layer's dir, "" if none.
func removedFile(layer agenticrc.Layer, changed []agenticrc.GuardedSetting) string {
	dir := agenticrc.LevelDir(layer.Path)
	hasRC := layer.Path != agenticrc.ToolsPath(dir)
	if hasRC {
		return ""
	}

	fromRC := func(s agenticrc.GuardedSetting) bool { return s.Key != agenticrc.ToolsSetting }
	if slices.ContainsFunc(changed, fromRC) {
		return agenticrc.RCPath(dir)
	}

	if len(layer.Config.Tools) == 0 {
		return layer.Path
	}
	return ""
}
