package run

import (
	"slices"
	"strconv"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/network/proxy"
)

// Hints for each kind the proxy flags; deniedHint returns the one for blocked hosts.
const (
	foreignHint    = "if the tool still uses a saved login, log it out so it uses the key; otherwise the agent may be using someone else's key."
	mismatchedHint = "the tool may be reaching a site that isn't allowlisted through an allowed host; tunnels must carry TLS for that host."
	missedHint     = "check that the tool reads one of the credential's env names and sends it in a listed header."
	noLoginHint    = "docker reads the login from DOCKER_CONFIG; check that the tool doesn't change it or log out. A registry with its token service on another host (e.g. GitLab) isn't supported."
	pathsHint      = "add the ones you want to allow to their host's paths in [[run.proxy.allowed_paths]]."
	pushesHint     = "set push = true on the registry's [[run.proxy.credentials]] entry to permit."
	refusedHint    = "list an internal host exactly in [run.proxy] allowed_hosts to permit its private address; loopback and link-local stay refused."
)

// blockedVerb says the proxy refused a request.
const blockedVerb = "blocked"

// proxyKind is one kind of flagged request in the report.
type proxyKind struct {
	title string
	// hint says what to do about it, if anything
	hint  string
	hosts proxy.HostCount
}

// flaggedKinds returns the kinds s has entries of, credential warnings first.
func flaggedKinds(s proxy.Summary, monitor bool) []proxyKind {
	blocked := blockedVerb
	if monitor {
		blocked = "would be blocked"
	}

	kinds := []proxyKind{
		{
			title: "Credential other than the injected key, " + blocked,
			hint:  foreignHint,
			hosts: s.Foreign,
		},
		{
			title: "TLS server name other than the host, " + blocked,
			hint:  mismatchedHint,
			hosts: s.Mismatched,
		},
		{
			title: "Credential hosts reached without the placeholder",
			hint:  missedHint,
			hosts: s.Missed,
		},
		{
			title: "Registries that never got their login",
			hint:  noLoginHint,
			hosts: s.NoLogin,
		},
		{
			title: "Hosts not on the allowlist, " + blocked,
			hint:  deniedHint(s.Allowable, monitor),
			hosts: s.Denied,
		},
		{
			title: "Paths no rule allows, " + blocked,
			hint:  pathsHint,
			hosts: s.Paths,
		},
		{
			title: "Push, delete or undecrypted requests to pull-only registries, blocked",
			hint:  pushesHint,
			hosts: s.Pushes,
		},
		{
			title: "Local or private addresses, blocked",
			hint:  refusedHint,
			hosts: s.Refused,
		},
	}

	return slices.DeleteFunc(kinds, func(k proxyKind) bool { return k.hosts.Count == 0 })
}

// deniedHint says how to allow the allowable blocked hosts.
func deniedHint(allowable proxy.HostCount, monitor bool) string {
	if allowable.Count == 0 {
		return ""
	}

	hint := "add the ones you trust to [run.proxy] in .agenticrc.toml, or to the list it already has"
	if monitor {
		hint += ", then drop --proxy-monitor"
	}

	return hint + ": " + allowedHostsLine(allowable.Names())
}

// allowedHostsLine returns hosts as an allowed_hosts line.
func allowedHostsLine(hosts []string) string {
	quoted := make([]string, 0, len(hosts))
	for _, host := range hosts {
		quoted = append(quoted, strconv.Quote(host))
	}
	return "allowed_hosts = [" + strings.Join(quoted, ", ") + "]"
}
