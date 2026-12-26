package run

import (
	"cmp"
	"strconv"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/config/precedence"
	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// resolveLimits resolves the tool's limits and Docker daemon, capped to r's CPUs.
func resolveLimits(flags Flags, rc *agenticrc.Config, r runner) (sandbox.ResourceLimits, sandbox.DindSpec) {
	caps := r.Capabilities()
	available := availableCPUs(r)

	limits := precedence.ResourceLimitsFor(flags.Limits, rc)
	configured := cmp.Or(flags.Limits.CPUs, rc.Run.CPUs)
	limits.CPUs = capCPUs("cpus", limits.CPUs, available, configured != "")

	dind := dindSpec(flags, rc, caps, limits)
	if dind.Enabled {
		dindConfigured := cmp.Or(flags.DindLimits.CPUs, rc.Run.Dind.CPUs)
		dind.Limits.CPUs = capCPUs("dind cpus", dind.Limits.CPUs, available, dindConfigured != "")
	}
	return limits, dind
}

// dindSpec resolves the Docker daemon of a run on a runtime offering caps.
func dindSpec(flags Flags, rc *agenticrc.Config, caps sandbox.Capabilities, toolLimits sandbox.ResourceLimits) sandbox.DindSpec {
	// A runtime without a daemon ignores dind, so its env names and registry hosts stay free
	enabled := caps.Dind && precedence.DindEnabled(flags.Dind, rc)
	limits := precedence.DindResourceLimitsFor(flags.DindLimits, rc, toolLimits)
	return sandbox.DindSpec{
		Enabled: enabled,
		Limits:  limits,
	}
}

// availableCPUs returns r's CPU count, 0 when unknown.
func availableCPUs(r runner) int {
	available, err := r.CPUs()
	if err != nil {
		logging.Warnf("could not check the CPU limit: %v", err)
		return 0
	}
	return available
}

// capCPUs lowers limit to available, with a warning naming it when warn is set.
func capCPUs(name, limit string, available int, warn bool) string {
	cpus, err := strconv.ParseFloat(limit, 64)
	if err != nil || available <= 0 || cpus <= float64(available) {
		return limit
	}

	if warn {
		logging.Warnf("%s %s is more than the %d available CPUs; using %d", name, limit, available, available)
	}
	return strconv.Itoa(available)
}
