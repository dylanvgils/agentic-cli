package credentials

import (
	"maps"
	"slices"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_presets_matchConfig(t *testing.T) {
	// Act
	names := slices.Sorted(maps.Keys(presets))

	// Assert
	assert.Equal(t, names, agenticrc.CredentialPresets)
}

func Test_presets(t *testing.T) {
	secret := writeSecret(t, "test-secret")
	for name := range presets {
		t.Run(name, func(t *testing.T) {
			// Arrange
			entries := []agenticrc.Credential{
				{
					Preset: name,
					Secret: secret,
				},
			}

			// Act
			resolved, err := Resolve(entries, nil)

			// Assert
			require.NoError(t, err, "the preset passes the proxy's validation")
			assert.NotEmpty(t, resolved[0].Env)
			assert.NotEmpty(t, resolved[0].Headers)
		})
	}
}

func Test_presets_github(t *testing.T) {
	secret := writeSecret(t, "test-secret")
	tests := []struct {
		name   string
		preset string
		host   string
		want   []string
	}{
		{
			name:   "github",
			preset: "github",
			want: []string{
				"api.github.com",
				"github.com",
			},
		},
		{
			name:   "copilot",
			preset: "copilot",
			want: []string{
				"api.github.com",
				"github.com",
				"api.githubcopilot.com",
				"api.individual.githubcopilot.com",
				"api.business.githubcopilot.com",
				"api.enterprise.githubcopilot.com",
			},
		},
		{
			name:   "github tenant",
			preset: "github",
			host:   "acme.ghe.com",
			want: []string{
				"acme.ghe.com",
				"api.acme.ghe.com",
			},
		},
		{
			name:   "copilot tenant",
			preset: "copilot",
			host:   "acme.ghe.com",
			want: []string{
				"acme.ghe.com",
				"api.acme.ghe.com",
				"copilot-api.acme.ghe.com",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			entries := []agenticrc.Credential{
				{
					Preset: tt.preset,
					Host:   tt.host,
					Secret: secret,
				},
			}

			// Act
			resolved, err := Resolve(entries, nil)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.want, resolved[0].Hosts)
			assert.Equal(t, []string{"GITHUB_TOKEN", "GH_TOKEN"}, resolved[0].Env)
			if tt.host != "" {
				assert.Equal(t, []string{"GH_HOST=acme.ghe.com"}, resolved[0].HostEnv)
				assert.Equal(t, sandbox.PlaceholderGitHubPAT, resolved[0].Format)
			}
		})
	}
}
