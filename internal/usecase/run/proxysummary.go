package run

import (
	"strconv"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
	"github.com/dylanvgils/agentic-cli/internal/infra/urlmatch"
	"github.com/dylanvgils/agentic-cli/internal/network/proxy"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// printProxySummary reports what the proxy log at logFile flagged, if anything, set apart from the tool output above it.
func printProxySummary(logFile string, mode sandbox.EgressMode) {
	s := proxy.ReadSummary(logFile)
	if !s.Flagged() {
		return
	}

	logging.Blank()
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

	hosts := strings.Join(s.Denied.Hosts, ", ")
	hint := "add the ones you trust to [run.proxy] in .agenticrc.toml"
	if monitor {
		hint += ", then drop --proxy-monitor"
		logging.Infof("proxy (monitor mode) observed %d request(s); %d would be blocked under the current allowlist: %s", s.Attempts, s.Denied.Count, hosts)
	} else {
		logging.Infof("proxy blocked %d request(s) to: %s", s.Denied.Count, hosts)
	}

	if line := allowedHostsLine(s.Denied.Hosts); line != "" {
		logging.Detail(hint + ": " + line)
	}
}

// allowedHostsLine returns allowed_hosts with the valid names in hosts, or "" without any.
func allowedHostsLine(hosts []string) string {
	var quoted []string
	for _, host := range hosts {
		if urlmatch.ValidHost(host) {
			quoted = append(quoted, strconv.Quote(host))
		}
	}
	if len(quoted) == 0 {
		return ""
	}
	return "allowed_hosts = [" + strings.Join(quoted, ", ") + "]"
}

// printPaths reports paths the path rules blocked, or would have blocked in monitor mode.
func printPaths(paths proxy.HostCount, monitor bool) {
	if paths.Count == 0 {
		return
	}

	verb := "blocked"
	if monitor {
		verb = "would block"
	}
	logging.Infof("proxy %s %d request(s) to paths no rule allows: %s", verb, paths.Count, strings.Join(paths.Hosts, ", "))
	logging.Detail("add the ones you want to allow to their host's paths in [[run.proxy.allowed_paths]].")
}

// printPushes reports requests to pull-only registries, blocked in both modes.
func printPushes(pushes proxy.HostCount) {
	if pushes.Count == 0 {
		return
	}

	hosts := strings.Join(pushes.Hosts, ", ")
	logging.Infof("proxy blocked %d push, delete or undecrypted request(s) to pull-only registries: %s", pushes.Count, hosts)
	logging.Detail("set push = true on the registry's [[run.proxy.credentials]] entry to permit.")
}

// printForeign warns about credentials other than the key, refused unless monitor.
func printForeign(foreign proxy.HostCount, monitor bool) {
	if foreign.Count == 0 {
		return
	}

	verb := "blocked"
	if monitor {
		verb = "would block"
	}
	hosts := strings.Join(foreign.Hosts, ", ")
	logging.Warnf("proxy %s %d request(s) with a credential other than the injected key: %s", verb, foreign.Count, hosts)
	logging.Detail("if the tool still uses a saved login, log it out so it uses the key; otherwise the agent may be using someone else's key.")
}

// printRefused reports hosts the address guard refused, which it does in both modes.
func printRefused(refused proxy.HostCount) {
	if refused.Count == 0 {
		return
	}

	hosts := strings.Join(refused.Hosts, ", ")
	logging.Infof("proxy refused %d request(s) to local or private addresses: %s", refused.Count, hosts)
	logging.Detail("list an internal host exactly in [run.proxy] allowed_hosts to permit its private address; loopback and link-local stay refused.")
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
	hosts := strings.Join(mismatched.Hosts, ", ")
	logging.Warnf("proxy %s %d tunnel(s) whose TLS server name wasn't the host they connected to: %s", verb, mismatched.Count, hosts)
	logging.Detail("the tool may be reaching a site that isn't allowlisted through an allowed host; tunnels must carry TLS for that host.")
}

// printMissed warns about credential hosts the tool reached without the placeholder.
func printMissed(missed proxy.HostCount) {
	if missed.Count == 0 {
		return
	}

	hosts := strings.Join(missed.Hosts, ", ")
	logging.Warnf("proxy saw %d connection(s) to credential hosts without the placeholder, so they likely ran unauthenticated: %s", missed.Count, hosts)
	logging.Detail("check that the tool reads one of the credential's env names and sends it in a listed header.")
}

// printNoLogin warns about registries that never got their login.
func printNoLogin(noLogin proxy.HostCount) {
	if noLogin.Count == 0 {
		return
	}

	hosts := strings.Join(noLogin.Hosts, ", ")
	logging.Warnf("proxy saw %d refused connection(s) to registries without their login: %s", noLogin.Count, hosts)
	logging.Detail("docker reads the login from DOCKER_CONFIG; check that the tool doesn't change it or log out. A registry with its token service on another host (e.g. GitLab) isn't supported.")
}
