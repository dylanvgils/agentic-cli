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

// CheckContextTrust trusts and approves the config when it sets docker_context.
func CheckContextTrust(project agenticrc.Project, toolHome string, trustFlag bool, approver Approver) (Approved, error) {
	layers := project.Layers
	setsContext := func(l agenticrc.Layer) bool { return l.Config.DockerContext != "" }
	if !slices.ContainsFunc(layers, setsContext) {
		return Approved{}, nil
	}

	dir := project.WorkDir
	if layer, ok := workspaceLayer(dir, layers); ok && layer.Config.DockerContext != "" {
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

// workspaceLayer returns dir's own config file from layers.
func workspaceLayer(dir string, layers []agenticrc.Layer) (agenticrc.Layer, bool) {
	for _, layer := range layers {
		if filepath.Dir(layer.Path) == dir {
			return layer, true
		}
	}
	return agenticrc.Layer{}, false
}
