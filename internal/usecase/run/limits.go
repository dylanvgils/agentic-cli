package run

import (
	"fmt"
	"strconv"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/config/precedence"
	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// resolveLimits resolves the tool's limits and Docker daemon, capped to r's CPUs.
func resolveLimits(req Request, rc *agenticrc.Config, r runner) (sandbox.ResourceLimits, sandbox.DindSpec) {
	flags := req.Flags
	caps := r.Capabilities()
	available := availableCPUs(r)

	limits := precedence.ResourceLimitsFor(flags.Limits, rc)
	source := cpusSource(req, rc)
	limits.CPUs = capCPUs(limits.CPUs, available, source)

	dind := dindSpec(flags, rc, caps, limits)
	if dind.Enabled {
		dindSource := dindCPUsSource(req, rc)
		dind.Limits.CPUs = capCPUs(dind.Limits.CPUs, available, dindSource)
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

// capCPUs lowers limit to available, with a warning when source set it.
func capCPUs(limit string, available int, source string) string {
	cpus, err := strconv.ParseFloat(limit, 64)
	if err != nil || available <= 0 || cpus <= float64(available) {
		return limit
	}

	if source != "" {
		logging.Warnf("%s is more than the %d available CPUs; using %d", source, available, available)
	}
	return strconv.Itoa(available)
}

// cpusSource names what sets the tool's CPU limit, "" for the default.
func cpusSource(req Request, rc *agenticrc.Config) string {
	if cpus := req.Flags.Limits.CPUs; cpus != "" {
		return "--cpus " + cpus
	}
	if rc.Run.CPUs == "" {
		return ""
	}
	key := fmt.Sprintf("[run] cpus = %q", rc.Run.CPUs)
	return layerSource(req.Project.Layers, key, setsCPUs)
}

// dindCPUsSource names what sets the Docker daemon's CPU limit, "" when inherited.
func dindCPUsSource(req Request, rc *agenticrc.Config) string {
	if cpus := req.Flags.DindLimits.CPUs; cpus != "" {
		return "--dind-cpus " + cpus
	}
	cpus := rc.Run.Dind.CPUs
	if cpus == "" {
		return ""
	}
	key := fmt.Sprintf("[run.dind] cpus = %q", cpus)
	return layerSource(req.Project.Layers, key, setsDindCPUs)
}

// setsCPUs reports whether rc sets the tool's CPU limit.
func setsCPUs(rc *agenticrc.Config) bool {
	return rc.Run.CPUs != ""
}

// setsDindCPUs reports whether rc sets the Docker daemon's CPU limit.
func setsDindCPUs(rc *agenticrc.Config) bool {
	return rc.Run.Dind.CPUs != ""
}
