//go:build integration

package proxy

import (
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/network/proxy"
	"github.com/dylanvgils/agentic-cli/test/integration/platform"
	"github.com/stretchr/testify/assert"
)

// TestProxyCredentials checks the upstream gets the secret while the client only ever sees the placeholder.
func TestProxyCredentials(t *testing.T) {
	t.Parallel()

	env := newServiceEnv(t)
	run := newProxyRun(t, env).
		allowing(credentialHost).
		withCredential().
		start()

	t.Run("upstream gets the secret, client the placeholder", func(t *testing.T) {
		// Act
		out := env.curl("https://"+credentialHost+"/",
			"--cacert", certsDir+"/proxy-ca.pem",
			"--include",
			"--header", "Authorization: Bearer "+testPlaceholder,
		)

		// Assert
		assert.Contains(t, out, "secret=match")
		assert.Contains(t, out, "HTTP/2 200", "the proxy multiplexes the decrypted tunnel")
		assert.Contains(t, out, "x-echo-authorization: Bearer "+testPlaceholder)
		assert.NotContains(t, out, testSecret)
		assert.Contains(t, run.log(), platform.ProxyEntry{
			Protocol:    platform.ProtocolHTTPS,
			Host:        credentialHost,
			Port:        "443",
			Decision:    platform.DecisionAllow,
			Enforced:    true,
			Intercepted: true,
		})
	})

	t.Run("foreign credential is refused", func(t *testing.T) {
		// Act
		out := env.curl("https://"+credentialHost+"/",
			"--cacert", certsDir+"/proxy-ca.pem",
			"--include",
			"--header", "Authorization: Bearer foreign-key",
		)

		// Assert
		assert.Contains(t, out, "HTTP/2 403")
		assert.Contains(t, out, "credential blocked by agentic proxy")
		assert.Contains(t, run.log(), platform.ProxyEntry{
			Protocol:    platform.ProtocolHTTPS,
			Host:        credentialHost,
			Port:        "443",
			Decision:    platform.DecisionDeny,
			Enforced:    true,
			Intercepted: true,
			Reason:      platform.ReasonForeignCredential,
		})
	})

	t.Run("CA key and credentials are deleted once loaded", func(t *testing.T) {
		// Act
		keyLeft := run.credentialFileExists(proxy.CAKeyFile)
		credsLeft := run.credentialFileExists("credentials.json")
		certLeft := run.credentialFileExists(proxy.CACertFile)

		// Assert - the CA cert stays, which proves the dir is right
		assert.False(t, keyLeft)
		assert.False(t, credsLeft)
		assert.True(t, certLeft)
	})
}
