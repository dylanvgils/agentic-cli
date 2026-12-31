package agentichome

import (
	"fmt"
	"path/filepath"
	"slices"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
)

// DirTruster trusts a dir.
type DirTruster interface {
	TrustDir(dir string) error
}

// Approver trusts dirs and approves settings.
type Approver interface {
	DirTruster
	SettingsApprover
}

// CheckContextTrust trusts and approves the config when it can change the Docker context.
func CheckContextTrust(project agenticrc.Project, toolHome string, trustFlag bool, approver Approver) (Approved, error) {
	canChange, err := canChangeContext(project, toolHome)
	if err != nil || !canChange {
		return Approved{}, err
	}

	dir := project.WorkDir
	if layer, ok := workspaceLayer(dir, project.Layers); ok && layer.Config.DockerContext != "" {
		if err := CheckTrust(dir, toolHome, trustFlag, approver); err != nil {
			return Approved{}, err
		}
	}

	return CheckSettings(project, toolHome, agenticrc.PhaseAny, approver)
}

// CheckTrust trusts dir, asking truster unless trustFlag is set.
func CheckTrust(dir, toolHome string, trustFlag bool, truster DirTruster) error {
	state, err := LoadState(toolHome)
	if err != nil {
		return fmt.Errorf("load trust state: %w", err)
	}

	if state.IsTrusted(dir) {
		return nil
	}

	if !trustFlag {
		if err := truster.TrustDir(dir); err != nil {
			return err
		}
	}

	return state.Trust(dir, toolHome)
}

// canChangeContext reports whether project sets or lost a docker_context or adds a root.
func canChangeContext(project agenticrc.Project, toolHome string) (bool, error) {
	state, err := LoadState(toolHome)
	if err != nil {
		return false, fmt.Errorf("load trust state: %w", err)
	}

	bareLost := func(dir string) bool {
		path := agenticrc.RCPath(dir)
		return state.hasApproved(path, agenticrc.DockerContextSetting)
	}
	canChange := slices.ContainsFunc(project.Layers, state.layerCanChangeContext) ||
		slices.ContainsFunc(project.BareDirs, bareLost)
	return canChange, nil
}

// workspaceLayer returns dir's own config file from layers.
func workspaceLayer(dir string, layers []agenticrc.Layer) (agenticrc.Layer, bool) {
	for _, layer := range layers {
		if filepath.Dir(layer.Path) == dir {
			return layer, true
		}
	}
	return agenticrc.Layer{}, false
}
