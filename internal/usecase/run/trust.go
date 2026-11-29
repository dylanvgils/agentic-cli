package run

import (
	"github.com/dylanvgils/agentic-cli/internal/config/agentichome"
	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
)

// checkSettings has prompter approve each layer's changed run settings.
// The returned Approved is what a run reads its settings from, so none can be used before this approval.
func checkSettings(project agenticrc.Project, toolHome string, prompter Prompter) (agentichome.Approved, error) {
	return agentichome.CheckSettings(project, toolHome, agenticrc.PhaseRun, prompter.ApproveSettings)
}
