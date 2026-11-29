package agentichome

import (
	"fmt"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
)

// ApproveFunc returns an error unless the user approves a layer's changed settings.
type ApproveFunc func(layer agenticrc.Layer, changed []agenticrc.GuardedSetting) error

// CheckSettings has approve confirm each layer's changed phase settings, since the agent can edit them, and records it.
func CheckSettings(layers []agenticrc.Layer, toolHome string, phase agenticrc.Phase, approve ApproveFunc) error {
	state, err := LoadState(toolHome)
	if err != nil {
		return fmt.Errorf("load trust state: %w", err)
	}

	for _, layer := range layers {
		if err := checkLayer(state, layer, toolHome, phase, approve); err != nil {
			return err
		}
	}
	return nil
}

// checkLayer has approve confirm layer's changed phase settings and records them; a no-op when none changed.
func checkLayer(state *State, layer agenticrc.Layer, toolHome string, phase agenticrc.Phase, approve ApproveFunc) error {
	approved := state.ApprovedSettingsOf(layer.Path)
	changed := layer.ChangedSettings(approved, phase)
	if len(changed) == 0 {
		return nil
	}

	if err := approve(layer, changed); err != nil {
		return err
	}

	if err := state.ApproveSettings(layer.Path, layer.Approve(approved, phase), toolHome); err != nil {
		return fmt.Errorf("save settings approval: %w", err)
	}
	return nil
}
