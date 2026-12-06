package precedence

import (
	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// DindInput carries the flag-derived values DindEnabled needs.
type DindInput struct {
	DindFlag   bool
	NoDindFlag bool
}

// DindEnabled resolves whether the Docker sidecar runs: --no-dind, then --dind, then config, default off.
func DindEnabled(in DindInput, rc *agenticrc.Config) bool {
	if in.NoDindFlag {
		return false
	}
	if in.DindFlag {
		return true
	}

	return setTrue(rc.Run.Dind.Enabled)
}

// DindResourceLimitsFor resolves each sidecar limit: flag, then [run.dind], then the tool's limit.
func DindResourceLimitsFor(flags sandbox.ResourceLimits, rc *agenticrc.Config, tool sandbox.ResourceLimits) sandbox.ResourceLimits {
	configured := sandbox.ResourceLimits(rc.Run.Dind.Limits)
	limits := flags.Or(configured)
	return limits.Or(tool)
}
