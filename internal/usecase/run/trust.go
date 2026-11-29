package run

import (
	"fmt"
	"path/filepath"
	"slices"

	"github.com/dylanvgils/agentic-cli/internal/config/agentichome"
	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/config/precedence"
)

// ResolveDockerContext returns flagVal, else the approved config's docker_context, else agentic.json's; a config one needs trust and approval first.
func ResolveDockerContext(flagVal string, project agenticrc.Project, toolHome string, trustFlag bool, prompter Prompter) (string, error) {
	if flagVal != "" {
		return flagVal, nil
	}

	layers := project.Layers
	if !slices.ContainsFunc(layers, func(l agenticrc.Layer) bool { return l.Config.DockerContext != "" }) {
		return precedence.DockerContext("", nil, toolHome), nil
	}

	dir := project.WorkDir
	if layer, ok := workspaceLayer(dir, layers); ok && layer.Config.DockerContext != "" {
		if err := checkTrust(dir, toolHome, trustFlag, prompter); err != nil {
			return "", err
		}
	}

	approved, err := agentichome.CheckSettings(project, toolHome, agenticrc.PhaseAny, prompter.ApproveSettings)
	if err != nil {
		return "", err
	}
	return precedence.DockerContext("", approved.Config(), toolHome), nil
}

// checkTrust errors unless dir is trusted, trusting it first when trustFlag is set or prompter approves.
func checkTrust(dir, toolHome string, trustFlag bool, prompter Prompter) error {
	state, err := agentichome.LoadState(toolHome)
	if err != nil {
		return fmt.Errorf("load trust state: %w", err)
	}

	if state.IsTrusted(dir) {
		return nil
	}

	if !trustFlag {
		if err := prompter.TrustDir(dir); err != nil {
			return err
		}
	}

	return state.Trust(dir, toolHome)
}

// checkSettings has prompter approve each layer's changed run settings.
// The returned Approved is what a run reads its settings from, so none can be used before this approval.
func checkSettings(project agenticrc.Project, toolHome string, prompter Prompter) (agentichome.Approved, error) {
	return agentichome.CheckSettings(project, toolHome, agenticrc.PhaseRun, prompter.ApproveSettings)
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
