package run

import (
	"fmt"
	"slices"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/config/precedence"
	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// featurePolicy is how a run handles a feature its runtime lacks.
type featurePolicy int

const (
	// policyRefuse refuses the run: the feature is a security control it relies on.
	policyRefuse featurePolicy = iota
	// policyWarn warns and runs: the runtime ignores the setting.
	policyWarn
)

// featureRule says how a run handles one Features field its runtime lacks.
type featureRule struct {
	field    func(*sandbox.Features) *bool       // the field it covers
	needed   func(Flags, *agenticrc.Config) bool // a run with these flags and config needs it
	relied   func(sandbox.RunSpec) bool          // optional: a spec relies on it, so checkSpec refuses it
	spec     string                              // relied: checkSpec's name for it
	policy   featurePolicy
	shadowed func(sandbox.Features) bool          // optional: a broader missing feature is reported instead
	refused  func(Request) string                 // refuse: names the feature and its source
	hint     string                               // refuse: prefix for "use --runtime docker"
	refuse   func(Request, sandbox.Runtime) error // refuse: an error of its own that replaces the joined one
	warn     func(Request) string                 // warn: the whole message
}

// featureRules covers every Features field, in field order.
var featureRules = []featureRule{
	{
		field:   func(f *sandbox.Features) *bool { return &f.Proxy },
		needed:  needsProxy,
		relied:  sandbox.RunSpec.ProxyEnabled,
		spec:    "the egress proxy",
		policy:  policyRefuse,
		refused: func(req Request) string { return fmt.Sprintf("the egress proxy (%s)", proxySource(req)) },
		hint:    "pass --no-proxy to run without the proxy, or ",
	},
	{
		field:    func(f *sandbox.Features) *bool { return &f.ProxyMonitor },
		needed:   needsProxyMonitor,
		relied:   func(rs sandbox.RunSpec) bool { return rs.Egress.Mode == sandbox.EgressMonitor },
		spec:     "proxy monitor mode",
		policy:   policyRefuse,
		shadowed: func(f sandbox.Features) bool { return f.Proxy },
		refused:  func(req Request) string { return fmt.Sprintf("proxy monitor mode (%s)", proxySource(req)) },
		hint:     "pass --proxy to enforce the allowlist instead, or ",
	},
	{
		field:  func(f *sandbox.Features) *bool { return &f.Dind },
		needed: needsDind,
		policy: policyWarn,
		warn: func(req Request) string {
			return fmt.Sprintf("%s has no Docker daemon, so it ignores %s", runtimeSource(req), dindSource(req))
		},
	},
	{
		field:    func(f *sandbox.Features) *bool { return &f.DindLimits },
		needed:   func(flags Flags, rc *agenticrc.Config) bool { return needsDind(flags, rc) && dindLimitsSet(flags, rc) },
		policy:   policyWarn,
		shadowed: func(f sandbox.Features) bool { return f.Dind },
		warn: func(req Request) string {
			return fmt.Sprintf("%s ignores the Docker daemon limits ([run.dind] or --dind-*); dockerd shares the VM's CPUs and memory", runtimeSource(req))
		},
	},
	{
		field:   func(f *sandbox.Features) *bool { return &f.CredentialInjection },
		needed:  func(_ Flags, rc *agenticrc.Config) bool { return setsCredentials(rc) },
		relied:  func(rs sandbox.RunSpec) bool { return len(rs.Credentials) > 0 },
		spec:    "credential injection",
		policy:  policyRefuse,
		refused: func(req Request) string { return fmt.Sprintf("proxy credentials (%s)", credentialsSource(req)) },
	},
	{
		field:    func(f *sandbox.Features) *bool { return &f.PullOnlyCredentials },
		needed:   func(_ Flags, rc *agenticrc.Config) bool { return setsPullOnly(rc) },
		relied:   func(rs sandbox.RunSpec) bool { return slices.ContainsFunc(rs.Credentials, isPullOnly) },
		spec:     "pull-only registry logins",
		policy:   policyRefuse,
		shadowed: func(f sandbox.Features) bool { return f.CredentialInjection },
		refuse:   refusePullOnly,
	},
	{
		field:  func(f *sandbox.Features) *bool { return &f.PathRules },
		needed: func(flags Flags, rc *agenticrc.Config) bool { return setsPathRules(rc) && viaProxy(flags, rc) },
		relied: func(rs sandbox.RunSpec) bool { return rs.ProxyEnabled() && rs.Egress.HasPathRules() },
		spec:   "path rules",
		policy: policyWarn,
		warn: func(req Request) string {
			rules := pathRulesSource(req)
			return fmt.Sprintf("msb's network rules can't limit hosts to paths, so they allow the hosts of %s on every path; use --proxy-backend agentic to limit them", rules)
		},
	},
	{
		field:  func(f *sandbox.Features) *bool { return &f.ProxyIntegrations },
		needed: needsIntegrations,
		policy: policyWarn,
		warn: func(req Request) string {
			runtime := runtimeSource(req)
			integrations := integrationsSource(req)
			return fmt.Sprintf("%s ignores %s; it can't route those tools through the proxy", runtime, integrations)
		},
	},
	{
		field: func(f *sandbox.Features) *bool { return &f.PidsLimit },
		needed: func(flags Flags, rc *agenticrc.Config) bool {
			return flags.Limits.PidsLimit != "" || rc.Run.PidsLimit != ""
		},
		policy: policyWarn,
		warn: func(req Request) string {
			return fmt.Sprintf("%s ignores the process limit ([run] pids_limit or --pids-limit); the VM has its own kernel", runtimeSource(req))
		},
	},
	{
		field:  func(f *sandbox.Features) *bool { return &f.PortsWithProxy },
		needed: func(flags Flags, rc *agenticrc.Config) bool { return portsSet(flags, rc) && viaProxy(flags, rc) },
		relied: func(rs sandbox.RunSpec) bool { return rs.ProxyEnabled() && len(rs.Ports) > 0 },
		spec:   "published ports with the egress proxy",
		policy: policyRefuse,
		refuse: refusePortsWithProxy,
	},
}

// reported reports whether r's feature is in missing and no broader missing feature covers it.
func (r featureRule) reported(missing sandbox.Features) bool {
	return *r.field(&missing) && (r.shadowed == nil || !r.shadowed(missing))
}

// requiredFeatures returns what a run with flags and rc needs.
func requiredFeatures(flags Flags, rc *agenticrc.Config) sandbox.Features {
	var need sandbox.Features
	for _, r := range featureRules {
		*r.field(&need) = r.needed(flags, rc)
	}
	return need
}

// specFeatures returns the security features rs relies on its runtime to enforce.
func specFeatures(rs sandbox.RunSpec) sandbox.Features {
	var need sandbox.Features
	for _, r := range featureRules {
		if r.relied != nil {
			*r.field(&need) = r.relied(rs)
		}
	}
	return need
}

// missingFeatures returns the features in need that offered lacks.
func missingFeatures(offered, need sandbox.Features) sandbox.Features {
	var missing sandbox.Features
	for _, r := range featureRules {
		*r.field(&missing) = *r.field(&need) && !*r.field(&offered)
	}
	return missing
}

// checkCapabilities refuses missing security features and warns about ignored settings.
func checkCapabilities(req Request, runtime sandbox.Runtime, offered sandbox.Features) error {
	needs := requiredFeatures(req.Flags, req.Project.Config)
	missing := missingFeatures(offered, needs)
	if err := refuseMissing(req, runtime, missing); err != nil {
		return err
	}

	warnIgnored(req, missing)
	return nil
}

// checkSpec refuses rs if it relies on a security feature offered lacks; a backstop for checkCapabilities, which refuses the
// request before any prompt, so a spec built some other way can't run with a control silently dropped.
func checkSpec(rs sandbox.RunSpec, offered sandbox.Features) error {
	needs := specFeatures(rs)
	missing := missingFeatures(offered, needs)

	var refused []string
	for _, r := range featureRules {
		if r.spec != "" && r.reported(missing) {
			refused = append(refused, r.spec)
		}
	}
	if len(refused) > 0 {
		return fmt.Errorf("the runtime can't enforce %s that the run asks for", strings.Join(refused, " or "))
	}
	return nil
}

// refuseMissing errors on missing security features, with a hint; a rule with an error of its own wins.
func refuseMissing(req Request, runtime sandbox.Runtime, missing sandbox.Features) error {
	var refused []string
	var hint string
	for _, r := range featureRules {
		if r.policy != policyRefuse || !r.reported(missing) {
			continue
		}
		if r.refuse != nil {
			return r.refuse(req, runtime)
		}
		refused = append(refused, r.refused(req))
		if hint == "" {
			hint = r.hint
		}
	}
	if len(refused) > 0 {
		source := runtimeSource(req)
		features := strings.Join(refused, " or ")
		return fmt.Errorf("%s does not support %s; %suse --runtime docker", source, features, hint)
	}
	return nil
}

// warnIgnored warns about settings the runtime ignores.
func warnIgnored(req Request, missing sandbox.Features) {
	for _, r := range featureRules {
		if r.policy == policyWarn && r.reported(missing) {
			logging.Warn(r.warn(req))
		}
	}
}

// refusePortsWithProxy errors on ports in a run of req on runtime whose egress goes through the proxy, naming what turns
// it on.
func refusePortsWithProxy(req Request, runtime sandbox.Runtime) error {
	cause := credentialsSource(req)
	hint := "use --runtime microsandbox"
	proxyMode := precedence.RequestedProxyMode(req.Flags.Proxy, req.Project.Config)
	if proxyMode.Enabled() {
		cause = proxySource(req)
		hint = "pass --no-proxy or " + hint
	}
	ports := portsSource(req)
	return fmt.Errorf("%s can't be used with the egress proxy (%s) on the %s runtime, as its run network has no route to the host; %s", ports, cause, runtime, hint)
}

// refusePullOnly errors on a pull-only registry login msb can't enforce.
func refusePullOnly(req Request, _ sandbox.Runtime) error {
	source := layerSource(req.Project.Layers, "[[run.proxy.credentials]]", setsPullOnly)
	return fmt.Errorf("msb's network rules can't keep the docker-registry login of %s pull-only; use --proxy-backend agentic, or set push = true on it to allow pushes", source)
}

// needsProxy reports whether flags or rc ask for the proxy, ignoring credentials.
func needsProxy(flags Flags, rc *agenticrc.Config) bool {
	mode := precedence.RequestedProxyMode(flags.Proxy, rc)
	return mode.Enabled()
}

// needsProxyMonitor reports whether flags or rc ask for the proxy's monitor mode.
func needsProxyMonitor(flags Flags, rc *agenticrc.Config) bool {
	return precedence.RequestedProxyMode(flags.Proxy, rc) == sandbox.EgressMonitor
}

// needsDind reports whether flags or rc ask for a Docker daemon.
func needsDind(flags Flags, rc *agenticrc.Config) bool {
	return precedence.DindEnabled(flags.Dind, rc)
}

// needsIntegrations reports whether a proxied run sets proxy integrations.
func needsIntegrations(flags Flags, rc *agenticrc.Config) bool {
	integrations := precedence.ProxyIntegrations(flags.Proxy, rc)
	return len(integrations) > 0 && viaProxy(flags, rc)
}

// viaProxy reports whether flags or rc ask for the proxy, or rc declares credentials.
func viaProxy(flags Flags, rc *agenticrc.Config) bool {
	return needsProxy(flags, rc) || setsCredentials(rc)
}

// dindLimitsSet reports whether flags or rc set Docker daemon limits.
func dindLimitsSet(flags Flags, rc *agenticrc.Config) bool {
	return flags.DindLimits != (sandbox.ResourceLimits{}) || rc.Run.Dind.Limits != (agenticrc.Limits{})
}

// isPullOnly reports whether cred is a pull-only registry login.
func isPullOnly(cred sandbox.Credential) bool {
	return cred.PullOnly
}
