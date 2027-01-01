package credentials

import (
	"bytes"
	"fmt"
	"log/slog"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/infra/redact"
	"github.com/dylanvgils/agentic-cli/internal/infra/secretstore"
	"github.com/dylanvgils/agentic-cli/internal/network/proxy"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResolve(t *testing.T) {
	secret := writeSecret(t, "test-secret\n")
	stubPresets(t, map[string]preset{
		"example": {
			hosts:   []string{"api.example.test", "git.example.test"},
			headers: []string{"X-Api-Key", "Authorization"},
			env:     []string{"EXAMPLE_TOKEN", "EXAMPLE_KEY"},
		},
		"other": {hosts: []string{"api.other.test"}, headers: []string{"X-Api-Key"}, env: []string{"OTHER_TOKEN"}},
		"tenanted": {
			hosts:   []string{"api.tenanted.test"},
			headers: []string{"Authorization"},
			env:     []string{"TENANT_TOKEN"},
			tenant: &tenant{
				domain: "tenant.test",
				hosts:  []string{tenantHost, "api." + tenantHost},
				env:    "TENANT_HOST",
				format: "test-format",
			},
		},
	})

	t.Run("preset expands to its hosts, headers and env", func(t *testing.T) {
		// Act
		resolved, err := Resolve([]agenticrc.Credential{{Preset: "example", Secret: secret}}, nil)

		// Assert
		require.NoError(t, err)
		require.Len(t, resolved, 1)
		assert.Equal(t, Resolved{
			Credential: sandbox.Credential{
				Name:    "EXAMPLE_TOKEN",
				Aliases: []string{"EXAMPLE_KEY"},
				Hosts:   []string{"api.example.test", "git.example.test"},
				Headers: []string{"X-Api-Key", "Authorization"},
				Secret:  "test-secret",
			},
			Origin: Origin{
				Source: secret,
				Path:   secret,
			},
		}, resolved[0])
	})

	t.Run("explicit env replaces the preset env", func(t *testing.T) {
		// Act
		resolved, err := Resolve([]agenticrc.Credential{
			{Preset: "example", Env: []string{"CUSTOM_TOKEN"}, Secret: secret},
		}, nil)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []string{"CUSTOM_TOKEN"}, resolved[0].Credential.EnvNames())
	})

	t.Run("generic entry uses its own host, header and env", func(t *testing.T) {
		// Arrange
		entry := agenticrc.Credential{
			Hosts:  []string{"api.custom.test"},
			Header: "Authorization",
			Env:    []string{"CUSTOM_TOKEN"},
			Secret: secret,
		}

		// Act
		resolved, err := Resolve([]agenticrc.Credential{entry}, nil)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []string{"api.custom.test"}, resolved[0].Credential.Hosts)
		assert.Equal(t, []string{"Authorization"}, resolved[0].Credential.Headers)
	})

	t.Run("entries merged from several config levels resolve in order", func(t *testing.T) {
		// Act
		resolved, err := Resolve([]agenticrc.Credential{
			{Preset: "example", Secret: secret},
			{Preset: "other", Secret: secret},
		}, nil)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []string{"api.example.test", "git.example.test"}, resolved[0].Credential.Hosts)
		assert.Equal(t, []string{"api.other.test"}, resolved[1].Credential.Hosts)
	})

	t.Run("host replaces the preset hosts with its tenant's, keeping an explicit env", func(t *testing.T) {
		// Act
		resolved, err := Resolve([]agenticrc.Credential{
			{Preset: "tenanted", Host: "acme.tenant.test", Env: []string{"CUSTOM_TOKEN"}, Secret: secret},
		}, nil)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []string{"acme.tenant.test", "api.acme.tenant.test"}, resolved[0].Credential.Hosts)
		assert.Equal(t, []string{"CUSTOM_TOKEN"}, resolved[0].Credential.EnvNames())
		assert.Equal(t, []string{"TENANT_HOST=acme.tenant.test"}, resolved[0].Credential.HostEnv)
		assert.Equal(t, sandbox.PlaceholderFormat("test-format"), resolved[0].Credential.Format)
	})

	t.Run("reads a store secret with its notice", func(t *testing.T) {
		// Arrange
		store := fakeStore{
			"github":   "test-secret",
			expiredKey: "github",
		}
		entries := []agenticrc.Credential{{
			Preset: "example",
			Secret: "store:github",
		}}

		// Act
		resolved, err := Resolve(entries, store)

		// Assert
		require.NoError(t, err)
		require.Len(t, resolved, 1)
		assert.Equal(t, redact.String("test-secret"), resolved[0].Credential.Secret)
		assert.Equal(t, "store:github", resolved[0].Source)
		assert.Empty(t, resolved[0].Path)
		assert.Equal(t, "secret github expired on 2020-01-01; replace it with: agentic secret set github", resolved[0].Notice)
	})

	t.Run("no entries resolve to nothing", func(t *testing.T) {
		// Act
		resolved, err := Resolve(nil, nil)

		// Assert
		require.NoError(t, err)
		assert.Empty(t, resolved)
	})

	t.Run("invalid entries are rejected", func(t *testing.T) {
		cases := map[string]agenticrc.Credential{
			`unknown preset "bogus"`: {Preset: "bogus", Secret: secret},
			"credential 1 (api.custom.test)": {
				Hosts:  []string{"api.custom.test"},
				Header: "X Api",
				Env:    []string{"CUSTOM_TOKEN"},
				Secret: secret,
			},
			`invalid env name "BAD-NAME"`:           {Preset: "example", Env: []string{"BAD-NAME"}, Secret: secret},
			`unsupported secret source "keychain:"`: {Preset: "example", Secret: "keychain:example-item"},
			`preset "example" doesn't take host`:    {Preset: "example", Host: "acme.tenant.test", Secret: secret},
			`host needs a preset that takes one`: {
				Hosts:  []string{"api.custom.test"},
				Header: "Authorization",
				Env:    []string{"CUSTOM_TOKEN"},
				Host:   "acme.tenant.test",
				Secret: secret,
			},
		}
		for want, entry := range cases {
			// Act
			_, err := Resolve([]agenticrc.Credential{entry}, nil)

			// Assert
			assert.ErrorContains(t, err, want)
		}
	})

	t.Run("invalid tenant host is rejected", func(t *testing.T) {
		for _, host := range []string{
			"https://acme.tenant.test",
			"acme.tenant.test:443",
			"*.tenant.test",
			"a.b.tenant.test",
			"tenant.test",
			"ACME.tenant.test",
			"acme.example.test",
		} {
			t.Run(host, func(t *testing.T) {
				// Act
				_, err := Resolve([]agenticrc.Credential{{Preset: "tenanted", Host: host, Secret: secret}}, nil)

				// Assert
				assert.EqualError(t, err, `credential 1 (preset tenanted): host "`+host+`" must be <tenant>.tenant.test: lowercase, without scheme, port, path or wildcard`)
			})
		}
	})

	t.Run("host claimed by two entries is rejected", func(t *testing.T) {
		// Arrange
		entries := []agenticrc.Credential{
			{Preset: "example", Secret: secret},
			{Hosts: []string{"API.example.test"}, Header: "Authorization", Env: []string{"CUSTOM_TOKEN"}, Secret: secret},
		}

		// Act
		_, err := Resolve(entries, nil)

		// Assert
		assert.ErrorContains(t, err, "host api.example.test is listed in more than one credential")
	})

	t.Run("same tenant in two entries is rejected", func(t *testing.T) {
		// Arrange
		entries := []agenticrc.Credential{
			{Preset: "tenanted", Host: "acme.tenant.test", Secret: secret},
			{Preset: "tenanted", Host: "acme.tenant.test", Env: []string{"OTHER_TENANT_TOKEN"}, Secret: secret},
		}

		// Act
		_, err := Resolve(entries, nil)

		// Assert
		assert.ErrorContains(t, err, "host acme.tenant.test is listed in more than one credential")
	})

	t.Run("two tenants are rejected", func(t *testing.T) {
		// Arrange
		entries := []agenticrc.Credential{
			{Preset: "tenanted", Host: "acme.tenant.test", Secret: secret},
			{Preset: "tenanted", Host: "other.tenant.test", Env: []string{"OTHER_TENANT_TOKEN"}, Secret: secret},
		}

		// Act
		_, resolveErr := Resolve(entries, nil)
		checkErr := Check(entries)

		// Assert
		want := "credentials: TENANT_HOST is set to both acme.tenant.test and other.tenant.test"
		require.EqualError(t, resolveErr, want)
		assert.EqualError(t, checkErr, want)
	})

	t.Run("env name set by two entries is rejected", func(t *testing.T) {
		// Arrange
		entries := []agenticrc.Credential{
			{Preset: "tenanted", Secret: secret},
			{Preset: "tenanted", Host: "acme.tenant.test", Secret: secret},
		}

		// Act
		_, resolveErr := Resolve(entries, nil)
		checkErr := Check(entries)

		// Assert
		want := "credentials: TENANT_TOKEN is set by more than one entry"
		require.EqualError(t, resolveErr, want)
		assert.EqualError(t, checkErr, want)
	})

	t.Run("bad secret contents are rejected", func(t *testing.T) {
		cases := map[string]string{
			"is empty":              " \n",
			"contains line breaks":  "line-one\nline-two\n",
			"or control characters": "test\tsecret",
		}
		for want, content := range cases {
			// Arrange
			path := writeSecret(t, content)

			// Act
			_, err := Resolve([]agenticrc.Credential{{Preset: "example", Secret: path}}, nil)

			// Assert
			assert.ErrorContains(t, err, want)
		}
	})

	t.Run("errors never contain the secret", func(t *testing.T) {
		// Arrange
		path := writeSecret(t, "test-secret\nsecond-line")

		// Act
		_, err := Resolve([]agenticrc.Credential{{Preset: "example", Secret: path}}, nil)

		// Assert
		require.Error(t, err)
		assert.NotContains(t, err.Error(), "test-secret")
	})
}

func TestCheck(t *testing.T) {
	stubPresets(t, map[string]preset{
		"example": {hosts: []string{"api.example.test"}, headers: []string{"Authorization"}, env: []string{"EXAMPLE_TOKEN"}},
	})

	t.Run("accepts presets and entries with env without reading secrets", func(t *testing.T) {
		// Arrange
		entries := []agenticrc.Credential{
			{Preset: "example", Secret: "/missing/secret"},
			{Hosts: []string{"api.custom.test"}, Header: "X-Api-Key", Env: []string{"CUSTOM_KEY"}, Secret: "/missing/secret"},
		}

		// Act
		err := Check(entries)

		// Assert
		assert.NoError(t, err)
	})

	t.Run("names the entry without env", func(t *testing.T) {
		// Arrange
		entries := []agenticrc.Credential{{Preset: "example"}, {Hosts: []string{"api.custom.test"}, Header: "X-Api-Key"}}

		// Act
		err := Check(entries)

		// Assert
		assert.EqualError(t, err, "credential 2 (api.custom.test): needs env, as the tool must send the placeholder")
	})

	t.Run("refuses an unknown preset", func(t *testing.T) {
		// Act
		err := Check([]agenticrc.Credential{{Preset: "unknown"}})

		// Assert
		assert.EqualError(t, err, `credential 1 (preset unknown): unknown preset "unknown"`)
	})
}

func TestHosts(t *testing.T) {
	stubPresets(t, map[string]preset{
		"example": {hosts: []string{"api.example.test", "git.example.test"}, headers: []string{"Authorization"}},
	})

	t.Run("expands presets and generic entries without reading secrets", func(t *testing.T) {
		// Arrange
		entries := []agenticrc.Credential{
			{Preset: "example", Secret: "/missing/secret"},
			{Hosts: []string{"api.custom.test"}, Header: "X-Api-Key", Secret: "/missing/secret"},
		}

		// Act
		hosts := Hosts(entries)

		// Assert
		assert.Equal(t, []string{"api.example.test", "git.example.test", "api.custom.test"}, hosts)
	})

	t.Run("unknown preset is skipped", func(t *testing.T) {
		// Act
		hosts := Hosts([]agenticrc.Credential{{Preset: "unknown", Secret: "/missing/secret"}})

		// Assert
		assert.Empty(t, hosts)
	})
}

func TestForProxy(t *testing.T) {
	for _, tc := range []struct {
		name string
		cred sandbox.Credential
		want proxy.Credential
	}{
		{
			name: "a tool credential",
			cred: sandbox.Credential{
				Name:    "EXAMPLE_TOKEN",
				Hosts:   []string{"api.example.test"},
				Headers: []string{"Authorization"},
				Secret:  "test-secret",
			},
			want: proxy.Credential{
				Hosts:       []string{"api.example.test"},
				Headers:     []string{"Authorization"},
				Placeholder: "agentic-example",
				Secret:      "test-secret",
			},
		},
		{
			name: "a pull-only registry login",
			cred: sandbox.Credential{
				Name:           "AGENTIC_REGISTRY_1",
				Hosts:          []string{"registry.example.test"},
				Headers:        []string{"Authorization"},
				Secret:         "test-secret",
				Username:       "robot$test",
				PullOnly:       true,
				ExchangesToken: true,
			},
			want: proxy.Credential{
				Hosts:          []string{"registry.example.test"},
				Headers:        []string{"Authorization"},
				Placeholder:    "agentic-example",
				Secret:         "test-secret",
				Registry:       true,
				PullOnly:       true,
				ExchangesToken: true,
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			cred := ForProxy(tc.cred, "agentic-example")

			// Assert
			assert.Equal(t, tc.want, cred)
		})
	}
}

func TestRegistryHosts(t *testing.T) {
	// Arrange
	entries := []agenticrc.Credential{
		{Preset: "github"},
		{Preset: "docker-registry", Host: "registry.example.test"},
	}

	// Act
	hosts := RegistryHosts(entries)

	// Assert
	assert.Equal(t, []string{"registry.example.test"}, hosts)
}

func TestPullOnlyHosts(t *testing.T) {
	// Arrange
	entries := []agenticrc.Credential{
		{Preset: "github"},
		{Preset: "docker-registry", Host: "pull.example.test"},
		{
			Preset: "docker-registry",
			Host:   "push.example.test",
			Push:   true,
		},
	}

	// Act
	hosts := PullOnlyHosts(entries)

	// Assert
	assert.Equal(t, []string{"pull.example.test"}, hosts)
}

func TestResolveSecret(t *testing.T) {
	store := fakeStore{
		"github":   "test-secret",
		expiredKey: "github",
	}

	for _, tc := range []struct {
		name string
		spec func(t *testing.T) string
		want func(spec string) Secret
	}{
		{
			name: "reads a store secret with its expiry notice",
			spec: func(*testing.T) string { return "store:github" },
			want: func(string) Secret {
				return Secret{
					Value: "test-secret",
					Origin: Origin{
						Notice: "secret github expired on 2020-01-01; replace it with: agentic secret set github",
						Source: "store:github",
					},
				}
			},
		},
		{
			name: "reads a file with its path",
			spec: func(t *testing.T) string { return writeSecret(t, "test-secret\n") },
			want: func(spec string) Secret {
				return Secret{
					Value: "test-secret",
					Origin: Origin{
						Source: spec,
						Path:   spec,
					},
				}
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			spec := tc.spec(t)

			// Act
			secret, err := ResolveSecret(spec, store)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tc.want(spec), secret)
		})
	}

	t.Run("passes a store error on", func(t *testing.T) {
		// Act
		_, err := ResolveSecret("store:aqua", store)

		// Assert
		require.ErrorIs(t, err, secretstore.ErrNotFound)
	})

	t.Run("refuses an unsupported source", func(t *testing.T) {
		// Act
		_, err := ResolveSecret("keychain:example", store)

		// Assert
		require.EqualError(t, err, `unsupported secret source "keychain:"`)
	})
}

func Test_checkPresets(t *testing.T) {
	const combined = `presets "github" and "copilot" can't be combined: copilot already includes github's hosts; ` +
		"keep only copilot, or limit github's tools"

	for _, tc := range []struct {
		name    string
		presets []string
		want    string
	}{
		{
			name:    "refuses github then copilot",
			presets: []string{"anthropic", "github", "copilot"},
			want:    combined,
		},
		{
			name:    "refuses copilot then github",
			presets: []string{"copilot", "github"},
			want:    combined,
		},
		{
			name:    "allows github alone",
			presets: []string{"github", "anthropic"},
		},
		{
			name:    "allows copilot alone",
			presets: []string{"copilot", "anthropic"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			var entries []agenticrc.Credential
			for _, preset := range tc.presets {
				entries = append(entries, agenticrc.Credential{Preset: preset, Secret: "/example.test/secret"})
			}

			// Act
			err := checkPresets(entries)

			// Assert
			if tc.want == "" {
				assert.NoError(t, err)
				return
			}
			assert.EqualError(t, err, tc.want)
		})
	}
}

func Test_sourcePath(t *testing.T) {
	// Act
	path := sourcePath(fileSource{path: "/secrets/example"})

	// Assert
	assert.Equal(t, "/secrets/example", path)
}

func TestResolved_redactsSecret(t *testing.T) {
	resolved := Resolved{
		Credential: sandbox.Credential{
			Hosts:  []string{"api.example.test"},
			Secret: "test-secret",
		},
		Origin: Origin{Source: "store:example"},
	}

	for _, tc := range []struct {
		name  string
		print func() string
	}{
		{
			name:  "plus v",
			print: func() string { return fmt.Sprintf("%+v", resolved) },
		},
		{
			name:  "go syntax",
			print: func() string { return fmt.Sprintf("%#v", resolved) },
		},
		{
			name: "slog attr",
			print: func() string {
				var buf bytes.Buffer
				slog.New(slog.NewTextHandler(&buf, nil)).Info("credential", "credential", resolved)
				return buf.String()
			},
		},
		{
			name: "slog json attr",
			print: func() string {
				var buf bytes.Buffer
				slog.New(slog.NewJSONHandler(&buf, nil)).Info("credential", "credential", resolved)
				return buf.String()
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			out := tc.print()

			// Assert
			assert.NotContains(t, out, "test-secret")
			assert.Contains(t, out, "api.example.test")
			assert.Contains(t, out, "store:example")
		})
	}
}
