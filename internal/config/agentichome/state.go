package agentichome

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/infra/hostfs"
)

// State holds what agentic records itself in $AGENTIC_HOME/state.json, apart from the settings users edit in agentic.json.
type State struct {
	TrustedDirs          []string             `json:"trusted_dirs,omitempty"`
	LastUpdateCheck      *time.Time           `json:"last_update_check,omitempty"`
	LastToolVersionCheck map[string]time.Time `json:"last_tool_version_check,omitempty"`
	// SettingApprovals maps a .agenticrc.toml path to its approved guarded settings; a missing key was approved unset
	SettingApprovals map[string]map[string]agenticrc.ApprovedSetting `json:"setting_approvals,omitempty"`
}

// LoadState reads $AGENTIC_HOME/state.json, returning an empty State if the file does not exist.
func LoadState(toolHome string) (*State, error) {
	data, err := os.ReadFile(StateFile(toolHome))
	if errors.Is(err, os.ErrNotExist) {
		return &State{}, nil
	}
	if err != nil {
		return nil, err
	}

	var state State
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, err
	}

	return &state, nil
}

// Save replaces $AGENTIC_HOME/state.json with the state, so a parallel run never loads a partial file.
func (state *State) Save(toolHome string) error {
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}

	return hostfs.Data.ReplaceFile(StateFile(toolHome), data)
}

// IsTrusted reports whether dir, once symlinks are resolved, is a trusted entry or below one; entries compare as stored, since a link inside one could otherwise widen trust.
func (state *State) IsTrusted(dir string) bool {
	realDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return false
	}

	for _, trusted := range state.TrustedDirs {
		trusted = filepath.Clean(trusted)

		if realDir == trusted {
			return true
		}

		if strings.HasPrefix(realDir, trusted+string(filepath.Separator)) {
			return true
		}
	}

	return false
}

// Trust appends dir's real path to the trusted directories and saves the state, so retargeting a symlinked dir later needs a new approval.
func (state *State) Trust(dir, toolHome string) error {
	realDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return err
	}

	state.TrustedDirs = append(state.TrustedDirs, realDir)
	return state.Save(toolHome)
}

// ApprovedSettingsOf returns the settings the user last approved for the config file at path.
func (state *State) ApprovedSettingsOf(path string) map[string]agenticrc.ApprovedSetting {
	return state.SettingApprovals[approvalKey(path)]
}

// ApproveSettings records approved as the guarded settings of the config file at path and saves the state.
func (state *State) ApproveSettings(path string, approved map[string]agenticrc.ApprovedSetting, toolHome string) error {
	if state.SettingApprovals == nil {
		state.SettingApprovals = make(map[string]map[string]agenticrc.ApprovedSetting)
	}
	state.SettingApprovals[approvalKey(path)] = approved
	return state.Save(toolHome)
}

// MarkToolChecked records tool as checked at, so `agentic run` skips its upstream check until the interval passes, and saves the state.
func (state *State) MarkToolChecked(tool string, at time.Time, toolHome string) error {
	if state.LastToolVersionCheck == nil {
		state.LastToolVersionCheck = make(map[string]time.Time)
	}
	state.LastToolVersionCheck[tool] = at
	return state.Save(toolHome)
}

// StateFile returns the path of state.json, which must never be mounted into a container.
func StateFile(toolHome string) string {
	return filepath.Join(toolHome, "state.json")
}

// approvalKey returns path with its dir resolved but not the file itself, so a config file linked to another project's gets its own approval.
func approvalKey(path string) string {
	dir := filepath.Dir(path)
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		dir = resolved
	}
	return filepath.Join(dir, filepath.Base(path))
}
