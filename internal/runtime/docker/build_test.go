package docker

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/image/layers"
	"github.com/dylanvgils/agentic-cli/internal/image/sidecars"
	"github.com/dylanvgils/agentic-cli/internal/image/toolimage"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/image/versions"
	"github.com/dylanvgils/agentic-cli/internal/infra/buildinfo"
	"github.com/dylanvgils/agentic-cli/internal/infra/platform"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWriteTempDockerfile(t *testing.T) {
	// Arrange
	content := "FROM scratch\nRUN echo hello\n"

	// Act
	tmpDir, err := writeTempDockerfile(content)
	defer os.RemoveAll(tmpDir) //nolint:errcheck

	// Assert
	require.NoError(t, err)
	path := filepath.Join(tmpDir, "Dockerfile")
	got, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, content, string(got))
	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
}

func Test_removeTempDir(t *testing.T) {
	// Arrange
	tmpDir, err := writeTempDockerfile("FROM scratch\n")
	require.NoError(t, err)

	// Act
	err = removeTempDir(tmpDir)()

	// Assert
	require.NoError(t, err)
	assert.NoDirExists(t, tmpDir)
}

func TestClient_BuildTool_labelError(t *testing.T) {
	// Arrange
	client := newTestClient()
	stubRunInteractive(t, client)
	stubDockerRunFixed(t, client, "1.0.0", nil)
	stubDockerRunWithStdinCapture(t, client, errors.New("disk full"))
	tool := tools.Tool{Name: "testtool"}

	// Act
	err := client.BuildTool(tool, "agentic-testtool", toolimage.BuildOptions{})

	// Assert
	require.EqualError(t, err, "label agentic-testtool: disk full")
}

func TestClient_BuildTool_prepareError(t *testing.T) {
	// Arrange
	client := newTestClient()
	built := stubRunInteractive(t, client)
	stubDockerRunFixed(t, client, "", errors.New("unreachable"))

	// Act
	err := client.BuildTool(tools.Tool{Name: "testtool"}, "agentic-testtool", toolimage.BuildOptions{Pull: true})

	// Assert
	require.Error(t, err)
	assert.Empty(t, built(), "nothing is built")
}

func TestClient_BuildTool(t *testing.T) {
	// Arrange
	client := newTestClient()
	stubRunInteractive(t, client)
	stubDockerRunFixed(t, client, "1.0.0", nil)
	var stampArgs []string
	stubDockerRunWithStdin(t, client, func(_ io.Reader, args ...string) (string, error) {
		stampArgs = args
		return "", nil
	})
	tool := tools.Tool{
		Name:           "testtool",
		DefinitionHash: "test-hash",
		Build:          tools.Build{Extras: []string{"node"}},
	}
	opts := toolimage.BuildOptions{BaseOverride: []string{"java"}}

	// Act
	err := client.BuildTool(tool, "agentic-testtool", opts)

	// Assert
	require.NoError(t, err, "the registry needn't know the tool")
	assert.Contains(t, stampArgs, "--label=agentic.tool.definition=test-hash")
	assert.Contains(t, stampArgs, "--label=agentic.base=java@1.0.0,node@1.0.0")
	assert.Contains(t, stampArgs, "--label=agentic.base.requested=java")
}

func Test_Client_prepareToolBuild(t *testing.T) {
	for _, tc := range []struct {
		name string
		opts toolimage.BuildOptions
		want []string
	}{
		{
			name: "pulls the base image with pull",
			opts: toolimage.BuildOptions{
				Pull:     true,
				Registry: "example.test",
				Versions: map[string]string{layers.BaseName: "12-slim"},
			},
			want: []string{"example.test/debian:12-slim"},
		},
		{
			name: "pulls the base image with no-cache",
			opts: toolimage.BuildOptions{NoCache: true},
			want: []string{"debian:" + versions.Defaults().Debian},
		},
		{
			name: "leaves the local base image otherwise",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			client := newTestClient()
			var pulled []string
			stubDockerRun(t, client, func(args ...string) (string, error) {
				if args[0] == "pull" {
					pulled = append(pulled, args[len(args)-1])
				}
				return "", nil
			})

			// Act
			err := client.prepareToolBuild(tc.opts)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tc.want, pulled)
		})
	}

	t.Run("checks the apt packages", func(t *testing.T) {
		// Arrange
		client := newTestClient()
		stubRunInteractive(t, client)
		stubDockerRunFixed(t, client, "badpkg", nil)
		opts := toolimage.BuildOptions{
			VerifyApt:   true,
			AptPackages: []string{"badpkg"},
		}

		// Act
		err := client.prepareToolBuild(opts)

		// Assert
		assert.EqualError(t, err, "apt packages not found: badpkg")
	})

	t.Run("returns a failed pull", func(t *testing.T) {
		// Arrange
		client := newTestClient()
		stubDockerRunFixed(t, client, "", errors.New("unreachable"))
		opts := toolimage.BuildOptions{
			Pull:     true,
			Registry: "example.test",
			Versions: map[string]string{layers.BaseName: "12-slim"},
		}

		// Act
		err := client.prepareToolBuild(opts)

		// Assert
		assert.EqualError(t, err, "pull example.test/debian:12-slim: unreachable")
	})
}

func TestBuildImage(t *testing.T) {
	client := newTestClient()
	tool := tools.Tool{Name: "claude"}

	get := stubRunInteractive(t, client)

	t.Run("default options build the context with the tag, host user and labels", func(t *testing.T) {
		// Act
		err := client.buildImage("/tmp/x", "ns-claude", tool, toolimage.BuildOptions{})

		// Assert
		require.NoError(t, err)
		args := get()
		host := platform.HostUser()
		assert.True(t, fakeOf(client).progress)
		assert.Equal(t, "build", args[0])
		assert.Equal(t, "/tmp/x", args[len(args)-1])
		for _, want := range []string{
			"--file=/tmp/x/Dockerfile",
			"--tag=ns-claude",
			"--build-arg=HOST_UID=" + strconv.Itoa(host.UID),
			"--build-arg=HOST_GID=" + strconv.Itoa(host.GID),
			"--label=" + sandbox.LabelProject + "=" + sandbox.LabelProjectVal,
			"--label=" + labelCLIVersion + "=" + buildinfo.Version,
			"--label=" + labelNamespace + "=ns",
			"--label=" + labelTool + "=claude",
		} {
			assert.Contains(t, args, want)
		}
		assert.True(t, hasArgWithPrefix(args, "--label="+labelBuilt+"="))
		for _, absent := range []string{
			"--pull",
			"--no-cache",
			"--build-arg=CACHEBUST",
			"--build-arg=SKIP_INSTALL_CHECKSUM",
			"--build-arg=DEBIAN_VERSION",
			"--label=" + labelPulled + "=",
		} {
			assert.False(t, hasArgWithPrefix(args, absent), "unexpected %s arg", absent)
		}
	})

	for _, tc := range []struct {
		name   string
		opts   toolimage.BuildOptions
		want   []string
		absent []string
	}{
		{
			name: "no-cache pulls and keeps the cache bust",
			opts: toolimage.BuildOptions{
				NoCache:   true,
				CacheBust: "shared-value",
			},
			want: []string{
				"--no-cache",
				"--pull",
				"--build-arg=CACHEBUST=shared-value",
			},
		},
		{
			name:   "pull pulls with the cache",
			opts:   toolimage.BuildOptions{Pull: true},
			want:   []string{"--pull"},
			absent: []string{"--no-cache"},
		},
		{
			name:   "cache bust adds its build arg",
			opts:   toolimage.BuildOptions{CacheBust: "shared-value"},
			want:   []string{"--build-arg=CACHEBUST=shared-value"},
			absent: []string{"--no-cache"},
		},
		{
			name: "apt refresh adds its build arg",
			opts: toolimage.BuildOptions{AptRefresh: "2026-08-21T00:00:00Z"},
			want: []string{"--build-arg=APT_REFRESH=2026-08-21T00:00:00Z"},
		},
		{
			name:   "a build without a pull keeps the last pull time",
			opts:   toolimage.BuildOptions{Pulled: "2026-08-21T07:18:37Z"},
			want:   []string{"--label=agentic.pulled=2026-08-21T07:18:37Z"},
			absent: []string{"--pull"},
		},
		{
			name: "a pull replaces the last pull time",
			opts: toolimage.BuildOptions{
				Pull:   true,
				Pulled: "2026-08-21T07:18:37Z",
			},
			want:   []string{"--pull"},
			absent: []string{"--label=agentic.pulled=2026-08-21T07:18:37Z"},
		},
		{
			name: "external caches add a flag each",
			opts: toolimage.BuildOptions{
				CacheFrom: []string{"type=local,src=/a", "type=local,src=/b"},
				CacheTo:   []string{"type=local,dest=/a,mode=max"},
			},
			want: []string{
				"--cache-from=type=local,src=/a",
				"--cache-from=type=local,src=/b",
				"--cache-to=type=local,dest=/a,mode=max",
			},
		},
		{
			name: "skip install checksum adds its build arg",
			opts: toolimage.BuildOptions{SkipInstallChecksum: true},
			want: []string{"--build-arg=SKIP_INSTALL_CHECKSUM=true"},
		},
		{
			name: "debian version adds its build arg",
			opts: toolimage.BuildOptions{Versions: map[string]string{"debian": "trixie-slim"}},
			want: []string{"--build-arg=DEBIAN_VERSION=trixie-slim"},
		},
		{
			name: "extra versions add uppercased build args",
			opts: toolimage.BuildOptions{
				BaseOverride: []string{"node", "dotnet", "java"},
				Versions:     map[string]string{"node": "20.11.0", "java": "21", "dotnet": "8"},
			},
			want: []string{"--build-arg=NODE_VERSION=20.11.0", "--build-arg=JAVA_VERSION=21", "--build-arg=DOTNET_VERSION=8"},
		},
		{
			name:   "extras without a version add no build arg",
			opts:   toolimage.BuildOptions{BaseOverride: []string{"node", "java"}, Versions: map[string]string{"java": ""}},
			absent: []string{"--build-arg=NODE_VERSION", "--build-arg=JAVA_VERSION"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			err := client.buildImage("/tmp/x", "agentic-test", tool, tc.opts)

			// Assert
			require.NoError(t, err)
			args := get()
			for _, want := range tc.want {
				assert.Contains(t, args, want)
			}
			for _, absent := range tc.absent {
				assert.False(t, hasArgWithPrefix(args, absent), "unexpected %s arg", absent)
			}
			wantPulled := tc.opts.Pull || tc.opts.NoCache || tc.opts.Pulled != ""
			hasPulled := hasArgWithPrefix(args, "--label="+labelPulled+"=")
			assert.Equal(t, wantPulled, hasPulled, "pulled label only when pulled")
		})
	}

	t.Run("an extra the tool requires adds its version build arg", func(t *testing.T) {
		// Arrange
		nodeTool := tools.Tool{
			Name:  "testtool",
			Build: tools.Build{Extras: []string{"node"}},
		}
		opts := toolimage.BuildOptions{Versions: map[string]string{"node": "24"}}

		// Act
		err := client.buildImage("/tmp/x", "agentic-testtool", nodeTool, opts)

		// Assert
		require.NoError(t, err)
		args := get()
		assert.Contains(t, args, "--build-arg=NODE_VERSION=24")
	})
}

func TestBuildFromContent_wiresDockerfileAndImageBuild(t *testing.T) {
	// Arrange
	client := newTestClient()
	get := stubRunInteractive(t, client)
	tool := tools.Tool{Name: "claude"}

	// Act
	err := client.buildFromContent("FROM scratch\n", "agentic-test", tool, toolimage.BuildOptions{})

	// Assert
	require.NoError(t, err)
	args := get()
	assert.Equal(t, "build", args[0])
	assert.Contains(t, args, "--tag=agentic-test")
}

func TestBuildProxyImage(t *testing.T) {
	client := newTestClient()

	t.Run("released version installs the published module from an isolated context", func(t *testing.T) {
		// Arrange
		get := stubRunInteractiveCapture(t, client)

		// Act
		err := client.BuildProxyImage("default-proxy", "v1.2.3", "", sidecars.BuildOptions{})

		// Assert
		require.NoError(t, err)
		args, dockerfile := get()
		assert.Contains(t, args, "--tag=default-proxy")
		assert.NotEmpty(t, args[len(args)-1], "context should be set")
		assert.Contains(t, dockerfile, "go install github.com/dylanvgils/agentic-cli/cmd/proxy@${AGENTIC_VERSION}")
	})

	t.Run("dev version compiles the supplied source tree as context", func(t *testing.T) {
		// Arrange
		get := stubRunInteractiveCapture(t, client)
		src := t.TempDir()

		// Act
		err := client.BuildProxyImage("default-proxy", "dev", src, sidecars.BuildOptions{})

		// Assert
		require.NoError(t, err)
		args, _ := get()
		assert.Equal(t, src, args[len(args)-1], "source dir should be the build context")
	})

	t.Run("dev version without source tree errors", func(t *testing.T) {
		// Arrange
		stubRunInteractiveCapture(t, client)

		// Act
		err := client.BuildProxyImage("default-proxy", "dev", "", sidecars.BuildOptions{})

		// Assert
		require.Error(t, err)
		assert.Contains(t, err.Error(), "source tree")
	})

	t.Run("labels the global image with the proxy tool but no namespace", func(t *testing.T) {
		// Arrange - the proxy image is global, not namespaced (see tools.ProxyImage)
		get := stubRunInteractiveCapture(t, client)

		// Act
		err := client.BuildProxyImage("myproject-proxy", "v1.2.3", "", sidecars.BuildOptions{})

		// Assert
		require.NoError(t, err)
		args, _ := get()
		assert.Contains(t, args, "--label="+labelTool+"=proxy")
		assert.False(t, hasArgWithPrefix(args, "--label="+labelNamespace+"="))
	})

	for _, tc := range []struct {
		name     string
		opts     sidecars.BuildOptions
		wantPull bool
	}{
		{name: "no-cache pulls", opts: sidecars.BuildOptions{NoCache: true}, wantPull: true},
		{name: "pull pulls", opts: sidecars.BuildOptions{Pull: true}, wantPull: true},
		{name: "default does not pull"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			get := stubRunInteractiveCapture(t, client)

			// Act
			err := client.BuildProxyImage("agentic-proxy", "v1.2.3", "", tc.opts)

			// Assert
			require.NoError(t, err)
			args, _ := get()
			assert.Equal(t, tc.wantPull, slices.Contains(args, "--pull"))
		})
	}
}

func TestBuildDindImage(t *testing.T) {
	client := newTestClient()

	t.Run("builds the hardened dockerfile with the dind tool label, always pulling the upstream base", func(t *testing.T) {
		// Arrange
		get := stubRunInteractiveCapture(t, client)

		// Act
		err := client.BuildDindImage("agentic-dind", sidecars.BuildOptions{})

		// Assert
		require.NoError(t, err)
		args, dockerfile := get()
		assert.Contains(t, args, "--tag=agentic-dind")
		assert.Contains(t, args, "--label="+labelTool+"=dind")
		assert.Contains(t, dockerfile, "setcap cap_setuid=ep /usr/bin/newuidmap")
		assert.Contains(t, args, "--pull")
	})

	t.Run("build failure is wrapped", func(t *testing.T) {
		// Arrange
		stubRunInteractiveError(t, client, errors.New("boom"))

		// Act
		err := client.BuildDindImage("agentic-dind", sidecars.BuildOptions{})

		// Assert
		require.ErrorContains(t, err, "docker sidecar image: boom")
	})
}

func TestBuildDockerdImage(t *testing.T) {
	client := newTestClient()
	parent := &ImageInfo{Image: "agentic-claude", FullID: "sha256:0f0f0f0f0f0f", User: "claude"}

	t.Run("builds on the local parent with the dockerd tool and parent labels, never pulling", func(t *testing.T) {
		// Arrange
		get := stubRunInteractiveCapture(t, client)

		// Act
		err := client.BuildDockerdImage("agentic-claude-dockerd", parent)

		// Assert
		require.NoError(t, err)
		args, dockerfile := get()
		assert.Contains(t, args, "--tag=agentic-claude-dockerd")
		assert.Contains(t, args, "--label="+labelTool+"=dockerd")
		assert.Contains(t, args, "--label="+labelDockerdParent+"=sha256:0f0f0f0f0f0f")
		assert.Contains(t, dockerfile, "FROM agentic-claude AS dockerd")
		assert.Contains(t, dockerfile, "USER claude\n")
		assert.NotContains(t, args, "--pull")
	})

	t.Run("build failure is wrapped", func(t *testing.T) {
		// Arrange
		stubRunInteractiveError(t, client, errors.New("boom"))

		// Act
		err := client.BuildDockerdImage("agentic-claude-dockerd", parent)

		// Assert
		require.ErrorContains(t, err, "dockerd image: boom")
	})
}
