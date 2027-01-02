package run

import (
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
	"github.com/dylanvgils/agentic-cli/internal/network/proxy"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// printProxySummary reports what the proxy log at logFile flagged, if anything, set apart from the tool output above it.
func printProxySummary(logFile string, mode sandbox.EgressMode) {
	s, err := proxy.ReadSummary(logFile)
	if err == nil && !s.Flagged() {
		return
	}

	logging.Blank()
	if err != nil {
		logging.Warnf("the proxy summary may be incomplete: %v", err)
	}

	printDenied(s, mode == sandbox.EgressMonitor)
	printPaths(s.Paths, mode == sandbox.EgressMonitor)
	printPushes(s.Pushes)
	printForeign(s.Foreign, mode == sandbox.EgressMonitor)
	printRefused(s.Refused)
	printMismatched(s.Mismatched, mode == sandbox.EgressMonitor)
	printMissed(s.Missed)
	printNoLogin(s.NoLogin)
}

// printDenied reports hosts the allowlist blocked, or would have blocked in monitor mode.
func printDenied(s proxy.Summary, monitor bool) {
	if s.Denied.Count == 0 {
		return
	}

	hosts := strings.Join(s.Denied.Names(), ", ")
	if monitor {
		logging.Infof("proxy (monitor mode) observed %d request(s); %d would be blocked under the current allowlist: %s", s.Attempts, s.Denied.Count, hosts)
	} else {
		logging.Infof("proxy blocked %d request(s) to: %s", s.Denied.Count, hosts)
	}

	if hint := deniedHint(s.Allowable, monitor); hint != "" {
		logging.Detail(hint)
	}
}

// printPaths reports paths the path rules blocked, or would have blocked in monitor mode.
func printPaths(paths proxy.HostCount, monitor bool) {
	if paths.Count == 0 {
		return
	}

	verb := blockedVerb
	if monitor {
		verb = "would block"
	}
	logging.Infof("proxy %s %d request(s) to paths no rule allows: %s", verb, paths.Count, strings.Join(paths.Names(), ", "))
	logging.Detail(pathsHint)
}

// printPushes reports requests to pull-only registries, blocked in both modes.
func printPushes(pushes proxy.HostCount) {
	if pushes.Count == 0 {
		return
	}

	hosts := strings.Join(pushes.Names(), ", ")
	logging.Infof("proxy blocked %d push, delete or undecrypted request(s) to pull-only registries: %s", pushes.Count, hosts)
	logging.Detail(pushesHint)
}

// printForeign warns about credentials other than the key, refused unless monitor.
func printForeign(foreign proxy.HostCount, monitor bool) {
	if foreign.Count == 0 {
		return
	}

	verb := blockedVerb
	if monitor {
		verb = "would block"
	}
	hosts := strings.Join(foreign.Names(), ", ")
	logging.Warnf("proxy %s %d request(s) with a credential other than the injected key: %s", verb, foreign.Count, hosts)
	logging.Detail(foreignHint)
}

// printRefused reports hosts the address guard refused, which it does in both modes.
func printRefused(refused proxy.HostCount) {
	if refused.Count == 0 {
		return
	}

	hosts := strings.Join(refused.Names(), ", ")
	logging.Infof("proxy refused %d request(s) to local or private addresses: %s", refused.Count, hosts)
	logging.Detail(refusedHint)
}

// printMismatched warns about tunnels whose TLS server name wasn't the host they asked for, refused unless monitor.
func printMismatched(mismatched proxy.HostCount, monitor bool) {
	if mismatched.Count == 0 {
		return
	}

	verb := "refused"
	if monitor {
		verb = "saw"
	}
	hosts := strings.Join(mismatched.Names(), ", ")
	logging.Warnf("proxy %s %d tunnel(s) whose TLS server name wasn't the host they connected to: %s", verb, mismatched.Count, hosts)
	logging.Detail(mismatchedHint)
}

// printMissed warns about credential hosts the tool reached without the placeholder.
func printMissed(missed proxy.HostCount) {
	if missed.Count == 0 {
		return
	}

	hosts := strings.Join(missed.Names(), ", ")
	logging.Warnf("proxy saw %d connection(s) to credential hosts without the placeholder, so they likely ran unauthenticated: %s", missed.Count, hosts)
	logging.Detail(missedHint)
}

// printNoLogin warns about registries that never got their login.
func printNoLogin(noLogin proxy.HostCount) {
	if noLogin.Count == 0 {
		return
	}

	hosts := strings.Join(noLogin.Names(), ", ")
	logging.Warnf("proxy saw %d refused connection(s) to registries without their login: %s", noLogin.Count, hosts)
	logging.Detail(noLoginHint)
}
