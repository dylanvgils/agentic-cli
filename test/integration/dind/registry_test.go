//go:build integration

package dind

import (
	"testing"

	"github.com/dylanvgils/agentic-cli/test/integration/platform"
	"github.com/stretchr/testify/assert"
)

// TestDindTrustsProxyCA checks the sidecar's dockerd trusts the proxy's CA.
func TestDindTrustsProxyCA(t *testing.T) {
	// Arrange
	registry := startRegistry(t)
	tool := dindRun(t, registry).
		WithProxy().
		AllowingPaths(registryHost, "/v2/**", "/service/token")

	// Act
	out := tool.Run(pullScript())

	// Assert - refused by the registry for lack of a login, not by dockerd for the cert
	assert.Contains(t, out, "pull=failed")
	assert.NotContains(t, out, "x509")
	assert.Contains(t, proxyHosts(t, tool), registryHost)
}

// proxyHosts returns the hosts in tool's proxy access log.
func proxyHosts(t *testing.T, tool *platform.ToolRun) []string {
	t.Helper()
	var hosts []string
	for _, entry := range platform.ReadProxyLog(t, tool.ProxyLogFile()) {
		hosts = append(hosts, entry.Host)
	}

	return hosts
}
