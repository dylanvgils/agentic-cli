//go:build integration

package dind

import (
	"slices"
	"strings"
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

// TestDindRegistryLogin checks docker is logged in without the password.
func TestDindRegistryLogin(t *testing.T) {
	registry := startRegistry(t)
	secretPath := passwordFile(t)
	newRun := func(t *testing.T) *platform.ToolRun {
		return dindRun(t, registry).WithRegistryLogin(registryHost, registryUser, secretPath)
	}

	t.Run("pulls and builds without docker login", func(t *testing.T) {
		// Act
		out := newRun(t).Run(pullScript() + buildScript() + loginScript())

		// Assert
		assert.Contains(t, out, "pull=ok")
		assert.Contains(t, out, "build=ok")
		assert.Regexp(t, `login=robot\$agentic:agentic-[0-9a-f]{24}\n`, out)
		assert.Contains(t, out, "leak=no")
		assert.NotContains(t, out, "without their login")
		assert.NotContains(t, out, "pull-only registries")
	})

	t.Run("refuses a push", func(t *testing.T) {
		// Arrange
		tool := newRun(t)

		// Act
		out := tool.Run(pullScript() + pushScript())

		// Assert
		assert.Contains(t, out, "pull=ok")
		assert.Contains(t, out, "push=failed")
		assert.Contains(t, out, "pull-only registries: "+registryHost)
		assert.True(t, pushBlocked(t, tool), "the proxy log has the refused push")
	})

	t.Run("warns when docker doesn't use the login", func(t *testing.T) {
		// Act
		out := newRun(t).Run("export DOCKER_CONFIG=/tmp/empty\n" + pullScript())

		// Assert
		assert.Contains(t, out, "pull=failed")
		assert.Contains(t, out, "without their login")
	})

	t.Run("containers don't hold the password", func(t *testing.T) {
		// Arrange
		tool := newRun(t)
		var inspected string

		// Act
		tool.During(func() {
			args := append([]string{"inspect"}, tool.Containers()...)
			inspected = platform.Docker(t, args...)
		})

		// Assert
		assert.Contains(t, inspected, "agentic-docker-")
		assert.NotContains(t, inspected, registryPassword)
	})
}

// pushBlocked reports whether tool's proxy refused a registry change as pull-only.
func pushBlocked(t *testing.T, tool *platform.ToolRun) bool {
	t.Helper()
	entries := platform.ReadProxyLog(t, tool.ProxyLogFile())
	return slices.ContainsFunc(entries, func(e platform.ProxyEntry) bool {
		return e.Reason == platform.ReasonPullOnly && strings.HasPrefix(e.Path, "/v2/")
	})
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
