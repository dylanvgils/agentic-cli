//go:build integration

package perf

import (
	"testing"

	"github.com/dylanvgils/agentic-cli/test/integration/platform"
)

var (
	// localLoads run against the fake upstream, cheap enough for bigger batches.
	localLoads = []load{
		{requests: 100, concurrency: 1},
		{requests: 100, concurrency: 1, newConns: true},
		{requests: 320, concurrency: 32},
		{requests: 320, concurrency: 32, newConns: true},
	}

	// publicLoads stay small, as they hit a public host.
	publicLoads = []load{
		{requests: 20, concurrency: 1},
		{requests: 20, concurrency: 1, newConns: true},
		{requests: 40, concurrency: 8},
		{requests: 40, concurrency: 8, newConns: true},
	}
)

// TestPerfLocalUpstream measures requests to the fake upstream directly and through each runtime's agentic proxy: the
// proxy's own overhead, without internet latency.
func TestPerfLocalUpstream(t *testing.T) {
	startUpstream(t)
	rep := newReport(t)
	url := "https://" + upstreamHost + "/"

	rep.run(t, "direct", url, localLoads, direct(t, "agentic-net"))
	for _, rt := range platform.Runtimes() {
		t.Run(rt.Name, func(t *testing.T) {
			tool := platform.NewToolRun(t).
				On(rt).
				Allowing(upstreamHost).
				WithProxy()
			rep.run(t, rt.Name+" agentic tunnel", url, localLoads, tool.Run)
		})
	}
}

// TestPerfPublicHost measures requests to a public host directly, through agentic-proxy (tunneled and decrypted) and
// through msb's native rules, which can't reach the fake upstream. On macOS this shows the Docker Desktop detour.
func TestPerfPublicHost(t *testing.T) {
	platform.SkipWithoutInternet(t, publicHost)
	rep := newReport(t)
	url := "https://" + publicHost + "/"

	rep.run(t, "direct", url, publicLoads, direct(t, ""))
	for _, sc := range []struct {
		name string
		msb  bool
		tool func(t *testing.T) *platform.ToolRun
	}{
		{
			name: "docker agentic tunnel",
			tool: func(t *testing.T) *platform.ToolRun {
				return platform.NewToolRun(t).Allowing(publicHost).WithProxy()
			},
		},
		{
			name: "docker agentic decrypted",
			tool: func(t *testing.T) *platform.ToolRun {
				return platform.NewToolRun(t).AllowingPaths(publicHost, "/**").WithProxy()
			},
		},
		{
			name: "msb native",
			msb:  true,
			tool: func(t *testing.T) *platform.ToolRun {
				return platform.NewToolRun(t).InMicrosandbox().WithProxyBackend("native").Allowing(publicHost).WithProxy()
			},
		},
		{
			name: "msb agentic tunnel",
			msb:  true,
			tool: func(t *testing.T) *platform.ToolRun {
				return platform.NewToolRun(t).InMicrosandbox().WithProxyBackend("agentic").Allowing(publicHost).WithProxy()
			},
		},
		{
			name: "msb agentic decrypted",
			msb:  true,
			tool: func(t *testing.T) *platform.ToolRun {
				return platform.NewToolRun(t).InMicrosandbox().WithProxyBackend("agentic").AllowingPaths(publicHost, "/**").WithProxy()
			},
		},
	} {
		t.Run(sc.name, func(t *testing.T) {
			if sc.msb && !microsandbox() {
				t.Skip("msb unavailable")
			}
			rep.run(t, sc.name, url, publicLoads, sc.tool(t).Run)
		})
	}
}
