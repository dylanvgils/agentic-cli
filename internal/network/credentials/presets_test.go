package credentials

import (
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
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
	resolved, err := Resolve(entries)

	// Assert
	require.NoError(t, err, "every preset passes the proxy's validation and claims distinct hosts")
	for _, r := range resolved {
		assert.NotEmpty(t, r.Env)
		assert.NotEmpty(t, r.Headers)
	}
}

func Test_presets_githubHost(t *testing.T) {
	secret := writeSecret(t, "test-secret")

	t.Run("expands to the tenant hosts and sets GH_HOST", func(t *testing.T) {
		for _, tc := range []struct {
			name        string
			host        string
			wantHosts   []string
			wantHostEnv []string
		}{
			{
				name:      "without host",
				wantHosts: presets["github"].hosts,
			},
			{
				name:        "with host",
				host:        "acme.ghe.com",
				wantHosts:   []string{"acme.ghe.com", "api.acme.ghe.com", "copilot-api.acme.ghe.com"},
				wantHostEnv: []string{"GH_HOST=acme.ghe.com"},
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				// Act
				resolved, err := Resolve([]agenticrc.Credential{{Preset: "github", Host: tc.host, Secret: secret}})

				// Assert
				require.NoError(t, err)
				assert.Equal(t, tc.wantHosts, resolved[0].Hosts)
				assert.Equal(t, []string{"Authorization"}, resolved[0].Headers)
				assert.Equal(t, []string{"GITHUB_TOKEN", "GH_TOKEN"}, resolved[0].Env)
				assert.Equal(t, tc.wantHostEnv, resolved[0].HostEnv)
			})
		}
	})

	t.Run("refuses an invalid host", func(t *testing.T) {
		for _, host := range []string{"https://acme.ghe.com", "acme.ghe.com:443", "*.ghe.com", "a.b.ghe.com", "ghe.com", "ACME.ghe.com", "github.com"} {
			t.Run(host, func(t *testing.T) {
				// Act
				err := Check([]agenticrc.Credential{{Preset: "github", Host: host, Secret: secret}})

				// Assert
				assert.EqualError(t, err, `credential 1 (preset github): host "`+host+`" must be <tenant>.ghe.com: lowercase, without scheme, port, path or wildcard`)
			})
		}
	})
}
