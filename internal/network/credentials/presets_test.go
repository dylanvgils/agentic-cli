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
	for name, p := range presets {
		if p.registry {
			continue // Test_presets_dockerRegistry covers it
		}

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
			assert.NotEmpty(t, resolved[0].Credential.EnvNames())
			assert.NotEmpty(t, resolved[0].Credential.Headers)
		})
	}
}

func Test_presets_exchangesToken(t *testing.T) {
	// Act
	var exchanging []string
	for name, p := range presets {
		if p.exchangesToken {
			exchanging = append(exchanging, name)
		}
	}

	// Assert
	assert.ElementsMatch(t, []string{"copilot", "docker-registry"}, exchanging)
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
			assert.Equal(t, tt.want, resolved[0].Credential.Hosts)
			assert.Equal(t, []string{"GITHUB_TOKEN", "GH_TOKEN"}, resolved[0].Credential.EnvNames())
			if tt.host != "" {
				assert.Equal(t, []string{"GH_HOST=acme.ghe.com"}, resolved[0].Credential.HostEnv)
				assert.Equal(t, sandbox.PlaceholderGitHubPAT, resolved[0].Credential.Format)
			}
		})
	}
}

func Test_presets_dockerRegistry(t *testing.T) {
	secret := writeSecret(t, "test-secret")
	login := func(host string) agenticrc.Credential {
		return agenticrc.Credential{
			Preset:   "docker-registry",
			Host:     host,
			Username: "robot$test",
			Secret:   secret,
		}
	}

	t.Run("resolves several registries", func(t *testing.T) {
		// Arrange
		entries := []agenticrc.Credential{login("registry.example.test"), login("other.example.test")}

		// Act
		resolved, err := Resolve(entries, nil)

		// Assert
		require.NoError(t, err)
		require.Len(t, resolved, 2)
		assert.Equal(t, Resolved{
			Credential: sandbox.Credential{
				Name:           "AGENTIC_REGISTRY_1",
				Hosts:          []string{"registry.example.test"},
				Headers:        []string{"Authorization"},
				Secret:         "test-secret",
				Username:       "robot$test",
				PullOnly:       true,
				ExchangesToken: true,
			},
			Origin: Origin{
				Source: secret,
				Path:   secret,
			},
		}, resolved[0])
		assert.Equal(t, "AGENTIC_REGISTRY_2", resolved[1].Credential.Name)
		assert.Equal(t, []string{"other.example.test"}, resolved[1].Credential.Hosts)
	})

	for _, tc := range []struct {
		name    string
		host    string
		env     []string
		wantErr string
	}{
		{
			name:    "without host",
			wantErr: `credential 1 (preset docker-registry): preset "docker-registry" needs host`,
		},
		{
			name: "with env",
			host: "registry.example.test",
			env:  []string{"EXAMPLE_TOKEN"},
			wantErr: `credential 1 (preset docker-registry, registry.example.test): ` +
				`preset "docker-registry" doesn't take env, as docker reads the login from its config`,
		},
		{
			name: "Docker Hub",
			host: "docker.io",
			wantErr: `credential 1 (preset docker-registry, docker.io): ` +
				`host "docker.io" is Docker Hub, which preset "docker-registry" doesn't support`,
		},
	} {
		t.Run("refuses an entry "+tc.name, func(t *testing.T) {
			// Arrange
			entry := login(tc.host)
			entry.Env = tc.env

			// Act
			err := Check([]agenticrc.Credential{entry})

			// Assert
			assert.EqualError(t, err, tc.wantErr)
		})
	}
}

func Test_isRegistryHost(t *testing.T) {
	for host, want := range map[string]bool{
		"registry.example.test":         true,
		"registry":                      false,
		"Registry.example.test":         false,
		"registry.example.test:5000":    false,
		"registry.example.test/project": false,
		"https://registry.example.test": false,
		"*.example.test":                false,
		"192.0.2.1":                     false,
	} {
		t.Run(host, func(t *testing.T) {
			// Act
			ok := isRegistryHost(host)

			// Assert
			assert.Equal(t, want, ok)
		})
	}
}
