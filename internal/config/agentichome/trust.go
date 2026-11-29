package agentichome

import (
	"fmt"
	"path/filepath"
	"slices"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
)

// TrustDirFunc returns an error unless the user trusts dir.
type TrustDirFunc func(dir string) error

// CheckContextTrust trusts and approves the config files when one sets docker_context; the zero Approved when none does.
func CheckContextTrust(project agenticrc.Project, toolHome string, trustFlag bool, trustDir TrustDirFunc, approve ApproveFunc) (Approved, error) {
	layers := project.Layers
	if !slices.ContainsFunc(layers, func(l agenticrc.Layer) bool { return l.Config.DockerContext != "" }) {
		return Approved{}, nil
	}

	dir := project.WorkDir
	if layer, ok := workspaceLayer(dir, layers); ok && layer.Config.DockerContext != "" {
		if err := CheckTrust(dir, toolHome, trustFlag, trustDir); err != nil {
			return Approved{}, err
		}
	}

	return CheckSettings(project, toolHome, agenticrc.PhaseAny, approve)
}

// CheckTrust errors unless dir is trusted, trusting it first when trustFlag is set or trustDir approves.
func CheckTrust(dir, toolHome string, trustFlag bool, trustDir TrustDirFunc) error {
	state, err := LoadState(toolHome)
	if err != nil {
		return fmt.Errorf("load trust state: %w", err)
	}

	if state.IsTrusted(dir) {
		return nil
	}

	if !trustFlag {
		if err := trustDir(dir); err != nil {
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
