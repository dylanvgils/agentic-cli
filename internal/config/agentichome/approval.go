package agentichome

import (
	"fmt"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
)

// SettingsApprover approves a layer's changed settings.
type SettingsApprover interface {
	ApproveSettings(layer agenticrc.Layer, changed []agenticrc.GuardedSetting) error
}

// Approved is a project's config once CheckSettings approved it for a phase; only CheckSettings builds one.
type Approved struct {
	layers []agenticrc.Layer
	config *agenticrc.Config
	phase  agenticrc.Phase
}

// Config returns the approved merged config.
func (a Approved) Config() *agenticrc.Config {
	return a.config
}

// Layers returns the approved config files.
func (a Approved) Layers() []agenticrc.Layer {
	return a.layers
}

// Phase returns the phase whose settings were approved.
func (a Approved) Phase() agenticrc.Phase {
	return a.phase
}

// CheckSettings has approver confirm each layer's changed phase settings, since the agent can edit them, and records it.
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
	return Approved{layers: project.Layers, config: project.Config, phase: phase}, nil
}

// checkLayer has approver confirm layer's changed phase settings and records them; a no-op when none changed.
func checkLayer(state *State, layer agenticrc.Layer, toolHome string, phase agenticrc.Phase, approver SettingsApprover) error {
	approved := state.ApprovedSettingsOf(layer.Path)
	changed := layer.ChangedSettings(approved, phase)
	if len(changed) == 0 {
		return nil
	}

	if err := approver.ApproveSettings(layer, changed); err != nil {
		return err
	}

	if err := state.ApproveSettings(layer.Path, layer.Approve(approved, phase), toolHome); err != nil {
		return fmt.Errorf("save settings approval: %w", err)
	}
	return nil
}
