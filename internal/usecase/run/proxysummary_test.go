package run

import (
	"strings"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams/iostreamstest"
	"github.com/dylanvgils/agentic-cli/internal/network/proxy"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
	"github.com/stretchr/testify/assert"
)

func Test_printProxySummary(t *testing.T) {
	t.Run("sets what the log flagged apart from the tool output", func(t *testing.T) {
		// Arrange
		logFile := writeProxyLog(t,
			`{"host":"evil.example.test","decision":"deny"}`,
			`{"host":"localhost","decision":"deny","reason":"blocked-address"}`,
			`{"host":"api.example.test","decision":"allow","intercepted":true,"reason":"no-placeholder"}`,
			`{"host":"registry.example.test","decision":"allow","intercepted":true,"reason":"no-login"}`,
			`{"host":"pull.example.test","decision":"deny","intercepted":true,"path":"/v2/app","reason":"pull-only"}`,
			`{"host":"key.example.test","decision":"deny","intercepted":true,"reason":"foreign-credential"}`,
		)
		buf := iostreamstest.StubErr(t)

		// Act
		printProxySummary(logFile, sandbox.EgressEnforce)

		// Assert
		assert.True(t, strings.HasPrefix(buf.String(), "\nagentic: proxy blocked 1 request(s) to: evil.example.test"))
		assert.Contains(t, buf.String(), "proxy refused 1 request(s)")
		assert.Contains(t, buf.String(), "without the placeholder")
		assert.Contains(t, buf.String(), "registries without their login")
		assert.Contains(t, buf.String(), "pull-only registries: pull.example.test")
		assert.Contains(t, buf.String(), "other than the injected key: key.example.test")
	})

	t.Run("nothing flagged prints nothing", func(t *testing.T) {
		// Arrange
		logFile := writeProxyLog(t, `{"host":"api.anthropic.com","decision":"allow"}`)
		buf := iostreamstest.StubErr(t)

		// Act
		printProxySummary(logFile, sandbox.EgressMonitor)

		// Assert
		assert.Empty(t, buf.String())
	})
}

func Test_printFlagged(t *testing.T) {
	pushes := proxy.HostCount{Hosts: []string{"registry.example.test"}, Count: 2}
	paths := proxy.HostCount{Hosts: []string{"raw.example.test/other"}, Count: 2}
	foreign := proxy.HostCount{Hosts: []string{"api.example.test"}, Count: 2}
	summary := proxy.Summary{Denied: proxy.HostCount{Hosts: []string{"evil.example.test"}, Count: 1}, Attempts: 2}
	mismatched := proxy.HostCount{Hosts: []string{"cdn.example.test"}, Count: 1}

	for _, tc := range []struct {
		name  string
		print func()
		want  string
	}{
		{
			name:  "enforced mode reports blocked paths",
			print: func() { printPaths(paths, false) },
			want: "agentic: proxy blocked 2 request(s) to paths no rule allows: raw.example.test/other\n" +
				"   add the ones you want to allow to their host's paths in [[run.proxy.allowed_paths]].\n",
		},
		{
			name:  "monitor mode reports would-be-blocked paths",
			print: func() { printPaths(paths, true) },
			want: "agentic: proxy would block 2 request(s) to paths no rule allows: raw.example.test/other\n" +
				"   add the ones you want to allow to their host's paths in [[run.proxy.allowed_paths]].\n",
		},
		{
			name:  "no blocked paths print nothing",
			print: func() { printPaths(proxy.HostCount{}, false) },
		},
		{
			name:  "reports blocked pushes",
			print: func() { printPushes(pushes) },
			want: "agentic: proxy blocked 2 push, delete or undecrypted request(s) to pull-only registries: registry.example.test\n" +
				"   set push = true on the registry's [[run.proxy.credentials]] entry to permit.\n",
		},
		{
			name:  "no blocked pushes print nothing",
			print: func() { printPushes(proxy.HostCount{}) },
		},
		{
			name:  "warns about blocked foreign credentials",
			print: func() { printForeign(foreign, false) },
			want: "agentic: warning: proxy blocked 2 request(s) with a credential other than the injected key: api.example.test\n" +
				"   if the tool still uses a saved login, log it out so it uses the key; otherwise the agent may be using someone else's key.\n",
		},
		{
			name:  "monitor mode warns about would-be-blocked foreign credentials",
			print: func() { printForeign(foreign, true) },
			want: "agentic: warning: proxy would block 2 request(s) with a credential other than the injected key: api.example.test\n" +
				"   if the tool still uses a saved login, log it out so it uses the key; otherwise the agent may be using someone else's key.\n",
		},
		{
			name:  "no foreign credentials print nothing",
			print: func() { printForeign(proxy.HostCount{}, false) },
		},
		{
			name:  "enforced mode reports blocked hosts",
			print: func() { printDenied(summary, false) },
			want: "agentic: proxy blocked 1 request(s) to: evil.example.test\n" +
				"   add the ones you trust to [run.proxy] in .agenticrc.toml: allowed_hosts = [\"evil.example.test\"]\n",
		},
		{
			name:  "monitor mode reports would-be-blocked hosts out of all attempts",
			print: func() { printDenied(summary, true) },
			want: "agentic: proxy (monitor mode) observed 2 request(s); 1 would be blocked under the current allowlist: evil.example.test\n" +
				"   add the ones you trust to [run.proxy] in .agenticrc.toml, then drop --proxy-monitor: allowed_hosts = [\"evil.example.test\"]\n",
		},
		{
			name:  "nothing denied prints nothing",
			print: func() { printDenied(proxy.Summary{Attempts: 2}, true) },
		},
		{
			name:  "reports hosts the address guard refused",
			print: func() { printRefused(proxy.HostCount{Hosts: []string{"localhost"}, Count: 1}) },
			want: "agentic: proxy refused 1 request(s) to local or private addresses: localhost\n" +
				"   list an internal host exactly in [run.proxy] allowed_hosts to permit its private address; loopback and link-local stay refused.\n",
		},
		{
			name:  "nothing refused prints nothing",
			print: func() { printRefused(proxy.HostCount{}) },
		},
		{
			name:  "warns about refused tunnels",
			print: func() { printMismatched(mismatched, false) },
			want: "agentic: warning: proxy refused 1 tunnel(s) whose TLS server name wasn't the host they connected to: cdn.example.test\n" +
				"   the tool may be reaching a site that isn't allowlisted through an allowed host; tunnels must carry TLS for that host.\n",
		},
		{
			name:  "monitor mode says the tunnels were seen",
			print: func() { printMismatched(mismatched, true) },
			want: "agentic: warning: proxy saw 1 tunnel(s) whose TLS server name wasn't the host they connected to: cdn.example.test\n" +
				"   the tool may be reaching a site that isn't allowlisted through an allowed host; tunnels must carry TLS for that host.\n",
		},
		{
			name:  "nothing mismatched prints nothing",
			print: func() { printMismatched(proxy.HostCount{}, false) },
		},
		{
			name:  "warns about credential hosts reached without the placeholder",
			print: func() { printMissed(proxy.HostCount{Hosts: []string{"api.example.test"}, Count: 1}) },
			want: "agentic: warning: proxy saw 1 connection(s) to credential hosts without the placeholder, so they likely ran unauthenticated: api.example.test\n" +
				"   check that the tool reads one of the credential's env names and sends it in a listed header.\n",
		},
		{
			name:  "warns about registries without their login",
			print: func() { printNoLogin(proxy.HostCount{Hosts: []string{"registry.example.test"}, Count: 1}) },
			want: "agentic: warning: proxy saw 1 refused connection(s) to registries without their login: registry.example.test\n" +
				"   docker reads the login from DOCKER_CONFIG; check that the tool doesn't change it or log out. A registry with its token service on another host (e.g. GitLab) isn't supported.\n",
		},
		{
			name:  "no missing login prints nothing",
			print: func() { printNoLogin(proxy.HostCount{}) },
		},
		{
			name:  "nothing missed prints nothing",
			print: func() { printMissed(proxy.HostCount{}) },
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			buf := iostreamstest.StubErr(t)

			// Act
			tc.print()

			// Assert
			assert.Equal(t, tc.want, buf.String())
		})
	}
}

func Test_allowedHostsLine(t *testing.T) {
	for _, tc := range []struct {
		name  string
		hosts []string
		want  string
	}{
		{
			name:  "quotes every host",
			hosts: []string{"a.example.test", "192.0.2.1"},
			want:  `allowed_hosts = ["a.example.test", "192.0.2.1"]`,
		},
		{
			name:  "leaves out a name that could break out of the line",
			hosts: []string{"a.example.test", `b"]#`},
			want:  `allowed_hosts = ["a.example.test"]`,
		},
		{
			name:  "is empty without a valid host",
			hosts: []string{"*"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			line := allowedHostsLine(tc.hosts)

			// Assert
			assert.Equal(t, tc.want, line)
		})
	}
}
