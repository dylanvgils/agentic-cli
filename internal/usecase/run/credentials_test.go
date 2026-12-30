package run

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams/iostreamstest"
	"github.com/dylanvgils/agentic-cli/internal/infra/redact"
	"github.com/dylanvgils/agentic-cli/internal/network/credentials"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker/dockertest"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_Service_resolveCredentials(t *testing.T) {
	t.Run("no credentials resolves nothing", func(t *testing.T) {
		// Arrange
		layer := agenticrc.Layer{Path: "/example/.agenticrc.toml", Config: &agenticrc.Config{}}
		approved := approvedProject(t, agenticrc.Project{Layers: []agenticrc.Layer{layer}, Config: layer.Config})

		// Act
		resolved, err := newTestService(&dockertest.Fake{}, nil).resolveCredentials(approved, t.TempDir())

		// Assert
		require.NoError(t, err)
		assert.Empty(t, resolved)
	})

	t.Run("unapproved credentials are refused before reading the secret", func(t *testing.T) {
		// Arrange
		layer := credentialLayer(t, "/missing/secret")
		approved := approvedProject(t, agenticrc.Project{Layers: []agenticrc.Layer{layer}, Config: layer.Config})

		// Act
		_, err := newTestService(&dockertest.Fake{}, nil).resolveCredentials(approved, t.TempDir())

		// Assert
		assert.ErrorContains(t, err, "not approved")
	})

	t.Run("approved credentials are resolved", func(t *testing.T) {
		// Arrange
		toolHome := t.TempDir()
		secret := filepath.Join(t.TempDir(), "token")
		require.NoError(t, os.WriteFile(secret, []byte("test-secret\n"), 0o600))
		layer := credentialLayer(t, secret)
		approveSettings(t, layer, toolHome)
		approved := approvedProject(t, agenticrc.Project{Layers: []agenticrc.Layer{layer}, Config: layer.Config})

		// Act
		resolved, err := newTestService(&dockertest.Fake{}, nil).resolveCredentials(approved, toolHome)

		// Assert
		require.NoError(t, err)
		require.Len(t, resolved, 1)
		assert.Equal(t, redact.String("test-secret"), resolved[0].Value)
		assert.Equal(t, secret, resolved[0].Path)
	})
}

func Test_credentialSetup(t *testing.T) {
	resolved := []credentials.Resolved{{Env: []string{"EXAMPLE_API_KEY"}}}
	proxyInjects := runtimeConfig{Caps: sandbox.Capabilities{Isolation: sandbox.Isolation{CredentialsViaProxy: true}}}
	runtimeInjects := runtimeConfig{}

	t.Run("no credentials is a no-op even with the proxy off", func(t *testing.T) {
		// Act
		err := credentialSetup(runConfig{Runtime: proxyInjects}, mountSet{}, nil)

		// Assert
		assert.NoError(t, err)
	})

	t.Run("credentials without the proxy are an error", func(t *testing.T) {
		// Arrange
		c := runConfig{
			Runtime: proxyInjects,
			Egress:  egressConfig{Credentials: resolved},
		}

		// Act
		err := credentialSetup(c, mountSet{}, nil)

		// Assert
		assert.ErrorContains(t, err, "need the egress proxy")
	})

	t.Run("credentials with the proxy pass and leave the placeholders to the runtime", func(t *testing.T) {
		// Arrange
		c := runConfig{
			Runtime: proxyInjects,
			Egress: egressConfig{
				Mode:        sandbox.EgressMonitor,
				Credentials: resolved,
			},
		}
		mounts := mountSet{toolHome: t.TempDir()}

		// Act
		err := credentialSetup(c, mounts, nil)

		// Assert
		assert.NoError(t, err)
	})

	t.Run("a runtime that injects itself needs no proxy and gets no placeholders, but the same checks", func(t *testing.T) {
		// Arrange
		c := runConfig{
			Runtime: runtimeInjects,
			Egress:  egressConfig{Credentials: resolved},
		}
		mounts := mountSet{toolHome: t.TempDir()}

		// Act
		err := credentialSetup(c, mounts, nil)
		overrideErr := credentialSetup(c, mounts, []string{"EXAMPLE_API_KEY=value"})

		// Assert
		require.NoError(t, err)
		assert.ErrorContains(t, overrideErr, "set by a proxy credential")
	})
}

func Test_sandboxCredentials(t *testing.T) {
	// Arrange
	resolved := []credentials.Resolved{
		{
			Hosts:   []string{"api.example.test", "git.example.test"},
			Headers: []string{"Authorization"},
			Env:     []string{"EXAMPLE_TOKEN", "EXAMPLE_KEY"},
			HostEnv: []string{"GH_HOST=acme.ghe.com"},
			Format:  sandbox.PlaceholderGitHubPAT,
			Secret:  credentials.Secret{Value: "test-secret"},
		},
		{
			Hosts:    []string{"registry.example.test"},
			Headers:  []string{"Authorization"},
			Username: "robot$test",
			PullOnly: true,
			Secret:   credentials.Secret{Value: "other-secret"},
		},
	}

	// Act
	creds := sandboxCredentials(resolved)

	// Assert
	assert.Equal(t, []sandbox.Credential{
		{
			Name:    "EXAMPLE_TOKEN",
			Aliases: []string{"EXAMPLE_KEY"},
			Hosts:   []string{"api.example.test", "git.example.test"},
			Headers: []string{"Authorization"},
			Secret:  "test-secret",
			HostEnv: []string{"GH_HOST=acme.ghe.com"},
			Format:  sandbox.PlaceholderGitHubPAT,
		},
		{
			Name:     "AGENTIC_REGISTRY_2",
			Hosts:    []string{"registry.example.test"},
			Headers:  []string{"Authorization"},
			Secret:   "other-secret",
			Username: "robot$test",
			PullOnly: true,
		},
	}, creds)
}

func Test_checkCredentialEnv(t *testing.T) {
	t.Run("accepts names nothing else sets", func(t *testing.T) {
		// Arrange
		in := runConfig{Egress: egressConfig{Credentials: []credentials.Resolved{{Env: []string{"EXAMPLE_TOKEN"}}}}}

		// Act
		err := checkCredentialEnv(in, []string{"OTHER=value"})

		// Assert
		assert.NoError(t, err)
	})

	t.Run("refuses an env entry for the same name", func(t *testing.T) {
		for _, entry := range []string{"EXAMPLE_TOKEN=value", "EXAMPLE_TOKEN"} {
			t.Run(entry, func(t *testing.T) {
				// Arrange
				in := runConfig{Egress: egressConfig{Credentials: []credentials.Resolved{{Env: []string{"EXAMPLE_TOKEN"}}}}}

				// Act
				err := checkCredentialEnv(in, []string{entry})

				// Assert
				assert.ErrorContains(t, err, "set by a proxy credential")
			})
		}
	})

	t.Run("refuses names agentic manages", func(t *testing.T) {
		for _, name := range []string{"HTTPS_PROXY", "TOOL_HOME", "AGENTIC_PROXY_CA", "GIT_SSL_CAINFO"} {
			t.Run(name, func(t *testing.T) {
				// Arrange
				in := runConfig{Egress: egressConfig{Credentials: []credentials.Resolved{{Env: []string{name}}}}}

				// Act
				err := checkCredentialEnv(in, nil)

				// Assert
				assert.ErrorContains(t, err, "managed by agentic")
			})
		}
	})

	t.Run("refuses docker names only with dind", func(t *testing.T) {
		// Arrange
		in := runConfig{Egress: egressConfig{Credentials: []credentials.Resolved{{Env: []string{"DOCKER_HOST"}}}}}
		dindIn := in
		dindIn.Dind.Enabled = true

		// Act
		withoutDind := checkCredentialEnv(in, nil)
		withDind := checkCredentialEnv(dindIn, nil)

		// Assert
		require.NoError(t, withoutDind)
		assert.ErrorContains(t, withDind, "managed by agentic")
	})

	t.Run("refuses integration names only with the integration", func(t *testing.T) {
		// Arrange
		in := runConfig{Egress: egressConfig{Credentials: []credentials.Resolved{{Env: []string{"GRADLE_OPTS"}}}}}
		gradleIn := in
		gradleIn.Egress.Integrations = []string{"gradle"}

		// Act
		without := checkCredentialEnv(in, nil)
		with := checkCredentialEnv(gradleIn, nil)

		// Assert
		require.NoError(t, without)
		assert.ErrorContains(t, with, "managed by agentic")
	})

	t.Run("refuses a host env name only with a host entry", func(t *testing.T) {
		for _, tc := range []struct {
			name    string
			credEnv []string
			env     []string
			want    string
		}{
			{
				name:    "env entry",
				credEnv: []string{"GITHUB_TOKEN"},
				env:     []string{"GH_HOST=other.ghe.com"},
				want:    `--env: "GH_HOST" is set by a proxy credential's host and cannot be overridden`,
			},
			{
				name:    "credential env name",
				credEnv: []string{"GITHUB_TOKEN", "GH_HOST"},
				want:    `credential env "GH_HOST" is managed by agentic`,
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				// Arrange
				without := runConfig{Egress: egressConfig{Credentials: []credentials.Resolved{{Env: tc.credEnv}}}}
				with := runConfig{
					Egress: egressConfig{
						Credentials: []credentials.Resolved{{Env: tc.credEnv, HostEnv: []string{"GH_HOST=acme.ghe.com"}}},
					},
				}

				// Act
				withoutErr := checkCredentialEnv(without, tc.env)
				withErr := checkCredentialEnv(with, tc.env)

				// Assert
				require.NoError(t, withoutErr)
				assert.EqualError(t, withErr, tc.want)
			})
		}
	})
}

func Test_checkCredentialPaths(t *testing.T) {
	t.Run("secret outside every mount is accepted", func(t *testing.T) {
		// Arrange
		resolved := []credentials.Resolved{{
			Secret: credentials.Secret{Path: filepath.Join(t.TempDir(), "token")},
		}}
		mounts := mountSet{
			mounts:   parseMounts(t, "", t.TempDir()+":/data", "agentic-cache:/cache"),
			toolHome: t.TempDir(),
		}

		// Act
		err := checkCredentialPaths(resolved, mounts)

		// Assert
		assert.NoError(t, err)
	})

	t.Run("secret inside a bind mount is refused", func(t *testing.T) {
		// Arrange
		dir := t.TempDir()
		resolved := []credentials.Resolved{{
			Secret: credentials.Secret{Path: filepath.Join(dir, "nested", "token")},
		}}
		mounts := mountSet{mounts: parseMounts(t, "", dir+":/data:ro"), toolHome: t.TempDir()}

		// Act
		err := checkCredentialPaths(resolved, mounts)

		// Assert
		assert.ErrorContains(t, err, "which the tool container can access")
	})

	t.Run("secret inside a tool home mount is refused", func(t *testing.T) {
		// Arrange
		toolHome := t.TempDir()
		resolved := []credentials.Resolved{{
			Secret: credentials.Secret{Path: filepath.Join(toolHome, "claude", "token")},
		}}
		mounts := mountSet{
			mounts:   parseMounts(t, toolHome, "$TOOL_HOME/claude:$CONTAINER_HOME/.claude"),
			toolHome: toolHome,
		}

		// Act
		err := checkCredentialPaths(resolved, mounts)

		// Assert
		assert.ErrorContains(t, err, "which the tool container can access")
	})

	t.Run("secret inside cwd is refused", func(t *testing.T) {
		// Arrange
		cwd, err := os.Getwd()
		require.NoError(t, err)
		resolved := []credentials.Resolved{{
			Secret: credentials.Secret{Path: filepath.Join(cwd, "token")},
		}}

		// Act
		err = checkCredentialPaths(resolved, mountSet{})

		// Assert
		assert.ErrorContains(t, err, "which the tool container can access")
	})

	t.Run("symlink pointing into a mount is refused", func(t *testing.T) {
		// Arrange
		if runtime.GOOS == "windows" {
			t.Skip("symlinks need privileges on windows")
		}
		mounted := t.TempDir()
		target := filepath.Join(mounted, "token")
		require.NoError(t, os.WriteFile(target, []byte("test-secret"), 0o600))
		link := filepath.Join(t.TempDir(), "token")
		require.NoError(t, os.Symlink(target, link))
		resolved := []credentials.Resolved{{
			Secret: credentials.Secret{Path: link},
		}}
		mounts := mountSet{mounts: parseMounts(t, "", mounted+":/data"), toolHome: t.TempDir()}

		// Act
		err := checkCredentialPaths(resolved, mounts)

		// Assert
		assert.ErrorContains(t, err, "which the tool container can access")
	})
}

func Test_warnNotices(t *testing.T) {
	// Arrange
	stderr := iostreamstest.StubErr(t)
	creds := []credentials.Resolved{
		{
			Secret: credentials.Secret{Notice: "secret github expires on 2027-03-01"},
		},
		{},
	}

	// Act
	warnNotices(creds)

	// Assert
	assert.Equal(t, "agentic: warning: secret github expires on 2027-03-01\n", stderr.String())
}

func Test_checkProxyTrust(t *testing.T) {
	target := Target{ToolName: "claude", ImageName: "agentic-claude"}

	for _, tc := range []struct {
		name    string
		info    *docker.ImageInfo
		wantErr string
	}{
		{
			name: "an image with proxy trust passes",
			info: &docker.ImageInfo{ProxyTrust: true},
		},
		{
			name:    "an image without proxy trust is refused with the rebuild command",
			info:    &docker.ImageInfo{},
			wantErr: "agentic update claude",
		},
		{
			name: "a missing image passes, as it is built fresh",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			err := checkProxyTrust(target, tc.info)

			// Assert
			if tc.wantErr == "" {
				assert.NoError(t, err)
				return
			}
			assert.ErrorContains(t, err, tc.wantErr)
		})
	}

	skipped := Target{
		ToolName:       "claude",
		ImageName:      "agentic-claude",
		SkipEntrypoint: true,
	}
	for _, tc := range []struct {
		name     string
		info     *docker.ImageInfo
		wantWarn string
	}{
		{
			name:     "a skipped entrypoint on a Java image warns instead of refusing",
			info:     &docker.ImageInfo{Base: "node@24,java@21"},
			wantWarn: "agentic: warning: skipping the entrypoint: Java won't trust the proxy CA\n",
		},
		{
			name: "a skipped entrypoint on an image without Java passes silently",
			info: &docker.ImageInfo{Base: "node@24"},
		},
		{
			name: "a skipped entrypoint on a missing image passes silently",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			stderr := iostreamstest.StubErr(t)

			// Act
			err := checkProxyTrust(skipped, tc.info)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tc.wantWarn, stderr.String())
		})
	}
}

func Test_describeInjection(t *testing.T) {
	// Arrange
	creds := []credentials.Resolved{
		{
			Hosts: []string{"api.example.test", "git.example.test"},
			Secret: credentials.Secret{
				Value:  "test-secret",
				Source: "/home/user/.secrets/example",
			},
		},
		{
			Hosts: []string{"other.example.test"},
			Secret: credentials.Secret{
				Value:  "test-secret",
				Source: "/home/user/.secrets/other",
			},
		},
	}

	// Act
	desc := describeInjection(creds)

	// Assert
	assert.Equal(t, "api.example.test, git.example.test (/home/user/.secrets/example); other.example.test (/home/user/.secrets/other)", desc)
	assert.NotContains(t, desc, "test-secret")
}
