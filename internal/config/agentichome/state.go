package agentichome

import (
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
	// LastBaseCheck maps an image name to its last base image check
	LastBaseCheck map[string]time.Time `json:"last_base_check,omitempty"`
	// SettingApprovals maps a dir's .agenticrc.toml path to its approved settings
	SettingApprovals map[string]map[string]agenticrc.ApprovalRecord `json:"setting_approvals,omitempty"`
}

// LoadState reads $AGENTIC_HOME/state.json, returning an empty State if the file does not exist.
func LoadState(toolHome string) (*State, error) {
	path := StateFile(toolHome)
	state, err := hostfs.LoadJSON[State](path)
	if err != nil {
		return nil, err
	}
	return &state, nil
}

// Save replaces $AGENTIC_HOME/state.json with the state, so a parallel run never loads a partial file.
func (state *State) Save(toolHome string) error {
	path := StateFile(toolHome)
	return hostfs.Data.SaveJSON(path, state)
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

// ApprovedSettingsOf returns the approved settings for the dir of the config at path.
func (state *State) ApprovedSettingsOf(path string) map[string]agenticrc.ApprovalRecord {
	dir := realLevelDir(path)
	return state.SettingApprovals[agenticrc.RCPath(dir)]
}

// SaveApprovals saves approved as the record for the dir of the config at path.
func (state *State) SaveApprovals(path string, approved map[string]agenticrc.ApprovalRecord, toolHome string) error {
	if state.SettingApprovals == nil {
		state.SettingApprovals = make(map[string]map[string]agenticrc.ApprovalRecord)
	}

	dir := realLevelDir(path)
	rcPath := agenticrc.RCPath(dir)
	if len(approved) == 0 {
		delete(state.SettingApprovals, rcPath)
	} else {
		state.SettingApprovals[rcPath] = approved
	}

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

// MarkBaseChecked records image's base as checked at and saves the state.
func (state *State) MarkBaseChecked(image string, at time.Time, toolHome string) error {
	if state.LastBaseCheck == nil {
		state.LastBaseCheck = make(map[string]time.Time)
	}

	state.LastBaseCheck[image] = at

	return state.Save(toolHome)
}

// hasApproved reports whether key was approved as set for the dir of the config at path.
func (state *State) hasApproved(path, key string) bool {
	_, ok := state.ApprovedSettingsOf(path)[key]
	return ok
}

// layerCanChangeContext reports whether layer sets or lost a docker_context or adds root.
func (state *State) layerCanChangeContext(layer agenticrc.Layer) bool {
	setsContext := layer.Config.DockerContext != ""
	hadContext := state.hasApproved(layer.Path, agenticrc.DockerContextSetting)
	// Hides the files above it, and so their context
	newRoot := layer.Config.Root && !state.hasApproved(layer.Path, agenticrc.RootSetting)
	return setsContext || hadContext || newRoot
}

// StateFile returns the path of state.json, which must never be mounted into a container.
func StateFile(toolHome string) string {
	return filepath.Join(toolHome, "state.json")
}

// realLevelDir returns the real dir of the config at path, not following the file itself.
func realLevelDir(path string) string {
	dir := agenticrc.LevelDir(path)
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		return resolved
	}
	return dir
}
