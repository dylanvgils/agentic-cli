package credentials

import (
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_presets(t *testing.T) {
	// Arrange
	secret := writeSecret(t, "test-secret")
	var entries []agenticrc.Credential
	for name := range presets {
		entries = append(entries, agenticrc.Credential{Preset: name, Secret: secret})
	}

	// Act
	resolved, err := Resolve(entries, nil)

	// Assert
	require.NoError(t, err, "every preset passes the proxy's validation and claims distinct hosts")
	for _, r := range resolved {
		assert.NotEmpty(t, r.Env)
		assert.NotEmpty(t, r.Headers)
	}
}

func Test_presets_githubHost(t *testing.T) {
	// Arrange
	secret := writeSecret(t, "test-secret")

	// Act
	resolved, err := Resolve([]agenticrc.Credential{{Preset: "github", Host: "acme.ghe.com", Secret: secret}}, nil)

	// Assert
	require.NoError(t, err)
	assert.Equal(t, []string{"acme.ghe.com", "api.acme.ghe.com", "copilot-api.acme.ghe.com"}, resolved[0].Hosts)
	assert.Equal(t, []string{"GH_HOST=acme.ghe.com"}, resolved[0].HostEnv)
	assert.Equal(t, sandbox.PlaceholderGitHubPAT, resolved[0].Format)
}
