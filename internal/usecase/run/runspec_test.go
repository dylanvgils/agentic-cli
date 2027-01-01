package run

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/config/precedence"
	"github.com/dylanvgils/agentic-cli/internal/image/marketplace"
	"github.com/dylanvgils/agentic-cli/internal/image/toolimage"
	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams"
	"github.com/dylanvgils/agentic-cli/internal/infra/platform"
	"github.com/dylanvgils/agentic-cli/internal/network/credentials"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker/dockertest"
	"github.com/dylanvgils/agentic-cli/internal/runtime/microsandbox/microsandboxtest"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_Service_buildSpec(t *testing.T) {
	trusted := func(string) (*docker.ImageInfo, error) { return &docker.ImageInfo{ProxyTrust: true}, nil }
	d := &dockertest.Fake{InspectImageFn: trusted}

	t.Run("wires the target, input and config into the spec", func(t *testing.T) {
		// Arrange
		target := Target{ToolName: "claude", ImageName: "agentic-claude", ToolArgs: []string{"--from-cli"}}
		flags := Flags{
			ToolHome: t.TempDir(),
			Volumes:  []string{"/host:/container:rw"},
			Ports:    []string{"3000"},
			Proxy:    precedence.ProxyInput{MonitorFlag: true},
			DryRun:   true,
		}
		rc := &agenticrc.Config{Run: agenticrc.Run{
			Limits: agenticrc.Limits{PidsLimit: "512", CPUs: "2", Memory: "2g"},
			Args:   map[string][]string{"claude": {"--from-rc"}},
		}}
		svc := newTestService(d, nil)
		c := resolvedConfig(t, svc, target, flags, rc)

		// Act
		rs, err := svc.buildSpec(c, runFiles{})

		// Assert
		require.NoError(t, err)
		volume := sandbox.Mount{
			Source:  "/host",
			Target:  "/container",
			User:    true,
			Options: []string{"rw"},
		}
		assert.Contains(t, rs.Mounts, volume)
		assert.Equal(t, []sandbox.PortMapping{{Host: 3000, Guest: 3000}}, rs.Ports)
		assert.Equal(t, platform.HostUser(), *rs.User)
		assert.Equal(t, iostreams.IsTerminal(), rs.TTY, "a TTY only when stdin is a terminal")
		assert.Equal(t, flags.ToolHome, rs.ToolHome)
		assert.NotEmpty(t, rs.EphemeralDirs)
		assert.Equal(t, []string{"--from-rc", "--from-cli"}, rs.ToolArgs)
		assert.Equal(t, sandbox.ResourceLimits{PidsLimit: "512", CPUs: "2", Memory: "2g"}, rs.Limits)
		assert.Equal(t, rs.Limits, rs.Dind.Limits, "dind limits inherit the tool's")
		assert.Equal(t, sandbox.EgressMonitor, rs.Egress.Mode)
		for _, m := range rs.Mounts {
			assert.NotContains(t, m.Target, "CLAUDE.md", "no instructions mount without one in the config")
		}
		for _, e := range rs.Env {
			assert.NotContains(t, e, "AGENTIC_MARKETPLACES", "no marketplaces configured")
		}
	})

	t.Run("config mount through a planted symlink out of cwd is refused", func(t *testing.T) {
		// Arrange
		chdirSymlinkWorkspace(t)
		target := Target{ToolName: "claude", ImageName: "agentic-claude"}
		rc := &agenticrc.Config{Run: agenticrc.Run{Mounts: []string{"$PWD/escape:/workspace/escape"}}}

		svc := newTestService(d, nil)
		c := resolvedConfig(t, svc, target, Flags{ToolHome: t.TempDir()}, rc)

		// Act
		_, err := svc.buildSpec(c, runFiles{})

		// Assert
		assert.ErrorContains(t, err, "goes through workspace symlink")
	})

	t.Run("proxy wired with the resolved rules", func(t *testing.T) {
		// Arrange
		target := Target{ToolName: "claude", ImageName: "agentic-claude", SkipEntrypoint: true}
		rc := &agenticrc.Config{Run: agenticrc.Run{Proxy: agenticrc.Proxy{AllowedPaths: []agenticrc.AllowedPath{
			{Host: "raw.example.test", Paths: []string{"/org/repo/**"}},
		}}}}

		svc := newTestService(d, nil)
		flags := Flags{
			ToolHome: t.TempDir(),
			Proxy:    precedence.ProxyInput{ProxyFlag: true},
		}
		c := resolvedConfig(t, svc, target, flags, rc)

		// Act
		rs, err := svc.buildSpec(c, runFiles{})

		// Assert
		require.NoError(t, err)
		assert.True(t, rs.SkipEntrypoint)
		assert.Equal(t, sandbox.EgressEnforce, rs.Egress.Mode)
		assert.Equal(t, sandbox.AllowRule{
			Host:  "raw.example.test",
			Paths: []string{"/org/repo/**"},
		}, rs.Egress.Rules[len(rs.Egress.Rules)-1])
	})

	for _, tc := range []struct {
		name    string
		env     []string
		wantErr string
	}{
		{
			name: "a proxy CA points the trust vars at the system bundle",
		},
		{
			name:    "a proxy CA refuses overriding a trust var",
			env:     []string{"SSL_CERT_FILE=/certs/example.pem"},
			wantErr: `--env: "SSL_CERT_FILE" is set by agentic when the proxy decrypts TLS`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			target := Target{ToolName: "claude", ImageName: "agentic-claude"}
			svc := newTestService(d, nil)
			flags := Flags{
				ToolHome: t.TempDir(),
				Env:      tc.env,
			}
			c := resolvedConfig(t, svc, target, flags, &agenticrc.Config{})
			files := runFiles{CA: &sandbox.ProxyCA{CertPEM: []byte("test-ca")}}

			// Act
			rs, err := svc.buildSpec(c, files)

			// Assert
			if tc.wantErr != "" {
				require.EqualError(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Contains(t, rs.Env, "SSL_CERT_FILE="+toolimage.SystemCABundlePath)
			assert.Equal(t, files.CA, rs.Egress.CA)
		})
	}

	for _, tc := range []struct {
		name     string
		svc      *Service
		flags    Flags
		wantMode sandbox.EgressMode
	}{
		{
			name:     "proxy credentials wired for the docker runtime to place",
			svc:      newTestService(d, nil),
			flags:    Flags{Proxy: precedence.ProxyInput{ProxyFlag: true}},
			wantMode: sandbox.EgressEnforce,
		},
		{
			name: "native microsandbox credentials wired without the proxy, placeholder env or image inspect",
			svc:  newTestService(&dockertest.Fake{}, &microsandboxtest.Fake{}),
			flags: Flags{
				Runtime: sandbox.RuntimeMicrosandbox,
				Proxy: precedence.ProxyInput{
					NoProxy: true,
					Backend: agenticrc.BackendNative,
				},
			},
			wantMode: sandbox.EgressOff,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			target := Target{ToolName: "claude", ImageName: "agentic-claude"}
			flags := tc.flags
			flags.ToolHome = t.TempDir()
			c := resolvedConfig(t, tc.svc, target, flags, &agenticrc.Config{})
			c.Egress.Credentials = []credentials.Resolved{{
				Credential: sandbox.Credential{
					Name:    "EXAMPLE_API_KEY",
					Hosts:   []string{"api.example.test"},
					Headers: []string{"X-Api-Key"},
					Secret:  "test-secret",
				},
			}}

			// Act
			rs, err := tc.svc.buildSpec(c, runFiles{})

			// Assert
			require.NoError(t, err)
			assert.Equal(t, []sandbox.Credential{
				{
					Name:    "EXAMPLE_API_KEY",
					Hosts:   []string{"api.example.test"},
					Headers: []string{"X-Api-Key"},
					Secret:  "test-secret",
				},
			}, rs.Credentials)
			assert.Equal(t, tc.wantMode, rs.Egress.Mode)
		})
	}

	t.Run("proxy credentials rejected when the secret is mounted", func(t *testing.T) {
		// Arrange
		target := Target{ToolName: "claude", ImageName: "agentic-claude"}
		dir := t.TempDir()
		flags := Flags{
			ToolHome: t.TempDir(),
			Volumes:  []string{dir + ":/data"},
			Proxy:    precedence.ProxyInput{ProxyFlag: true},
		}
		svc := newTestService(d, nil)
		c := resolvedConfig(t, svc, target, flags, &agenticrc.Config{})
		c.Egress.Credentials = []credentials.Resolved{{
			Origin: credentials.Origin{Path: filepath.Join(dir, "token")},
		}}

		// Act
		_, err := svc.buildSpec(c, runFiles{})

		// Assert
		assert.ErrorContains(t, err, "which the tool container can access")
	})

	t.Run("dind rejects env overriding the docker host", func(t *testing.T) {
		// Arrange
		target := Target{ToolName: "claude", ImageName: "agentic-claude"}

		svc := newTestService(d, nil)
		flags := Flags{
			ToolHome: t.TempDir(),
			Dind:     precedence.DindInput{DindFlag: true},
			Env:      []string{"DOCKER_HOST=unix:///var/run/docker.sock"},
		}
		c := resolvedConfig(t, svc, target, flags, &agenticrc.Config{})

		// Act
		_, err := svc.buildSpec(c, runFiles{})

		// Assert
		assert.ErrorContains(t, err, "DOCKER_HOST")
	})

	t.Run("marketplace names wired into AGENTIC_MARKETPLACES env", func(t *testing.T) {
		// Arrange
		svc := newSyncingService(d, func(entries []marketplace.Entry, dirFor func(marketplace.Entry) string) ([]marketplace.Result, error) {
			return []marketplace.Result{{Entry: entries[0], Dir: dirFor(entries[0])}}, nil
		})
		target := Target{ToolName: "claude", ImageName: "agentic-claude"}
		c := resolvedConfig(t, svc, target, Flags{ToolHome: t.TempDir()}, &agenticrc.Config{})
		c.Marketplaces = []precedence.Marketplace{
			{Marketplace: agenticrc.Marketplace{Name: "acme"}},
		}

		// Act
		rs, err := svc.buildSpec(c, runFiles{})

		// Assert
		require.NoError(t, err)
		assert.Contains(t, rs.Env, "AGENTIC_MARKETPLACES=acme")
	})
}

func Test_Service_createRunFiles(t *testing.T) {
	// Arrange
	stubRunTempDir(t)
	c := newTestRunConfig(t)
	c.Runtime.Caps.CredentialsViaProxy = true
	c.Egress.Credentials = testResolved("EXAMPLE_API_KEY")
	c.Egress.Credentials[0].Credential.Hosts = []string{"api.example.test"}
	require.NoError(t, setupToolState(c.Tool, c.Homes.Tool))
	d := &dockertest.Fake{ReadImageFileFn: func(string, string) ([]byte, error) { return []byte("test-roots"), nil }}
	svc := newTestService(d, nil)

	// Act
	files, err := svc.createRunFiles(testRunID, c)

	// Assert
	require.NoError(t, err)
	assert.Contains(t, files.Instructions, "/.claude/CLAUDE.md")
	assert.Contains(t, files.CABundle, toolimage.SystemCABundlePath)
	assert.NotNil(t, files.CA)
}

func Test_Service_build(t *testing.T) {
	// Arrange
	stubRunTempDir(t)
	c := newTestRunConfig(t)
	c.Mounts.SandboxDirs = parseMounts(t, "", "app-modules:/workspace/node_modules")
	require.NoError(t, setupToolState(c.Tool, c.Homes.Tool))

	// Act
	rs, err := newTestService(&dockertest.Fake{}, nil).build(testRunID, c)

	// Assert
	require.NoError(t, err)
	assert.Equal(t, testRunID, rs.RunID)
	instructions := findMountTarget(t, rs.Mounts, "/home/agent/.claude/CLAUDE.md")
	got, err := os.ReadFile(instructions.Source)
	require.NoError(t, err)
	assert.Contains(t, string(got), "# Agentic container environment")
	assert.Contains(t, rs.Mounts, c.Mounts.SandboxDirs[0])
}
