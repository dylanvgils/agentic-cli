package docker

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/dylanvgils/agentic-cli/internal/image/layers"
	"github.com/dylanvgils/agentic-cli/internal/image/sidecars"
	"github.com/dylanvgils/agentic-cli/internal/image/toolimage"
	"github.com/dylanvgils/agentic-cli/internal/infra/cmdlog"
	"github.com/dylanvgils/agentic-cli/internal/infra/platform"
	"github.com/dylanvgils/agentic-cli/internal/runtime/dind"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_startDind(t *testing.T) {
	client := newTestClient()

	stubTiming(t, client, func(tm *timing) { tm.dindReadyTimeout, tm.dindPollInterval = 0, 0 })
	newSpec := func(t *testing.T) sandbox.RunSpec {
		return sandbox.RunSpec{
			RunID:    testRunID,
			User:     &testUser,
			ToolHome: t.TempDir(),
			Dind:     sandbox.DindSpec{},
		}
	}

	t.Run("joins the run network with a clear address pool, writes run files and probes the sidecar", func(t *testing.T) {
		// Arrange
		get := stubDockerRunCapture(t, client)
		rs := toolRun{
			RunSpec:   newSpec(t),
			container: "agentic-claude-abc",
			network:   "agentic-run-abc",
		}

		// Act
		handle, err := client.startDind(rs, nil, nil)

		// Assert
		require.NoError(t, err)
		calls := get()
		assert.Nil(t, findCall(calls, "network", "create"), "startSidecars owns the run network")
		assert.Contains(t, findCall(calls, "run"), "--network=agentic-run-abc")
		assert.NotNil(t, findCall(calls, "network", "inspect", arg("format", subnetsFormat), "agentic-run-abc"))
		assert.Contains(t, findCall(calls, "run"), "--default-address-pool=base=10.200.0.0/16,size=24")
		assert.NotNil(t, findCall(calls, "exec"), "should probe dockerd before returning")
		assert.FileExists(t, filepath.Join(handle.runDir, "client", "cert.pem"))
		assert.FileExists(t, filepath.Join(handle.runDir, "seccomp.json"))
		assert.FileExists(t, filepath.Join(handle.runDir, "etc", "passwd"))
		assert.DirExists(t, filepath.Join(handle.runDir, "config"))
	})

	t.Run("refuses when the run network's subnets can't be read", func(t *testing.T) {
		// Arrange
		get := stubDockerRunCapture(t, client, "network inspect")
		rs := toolRun{
			RunSpec: newSpec(t),
			network: "agentic-run-abc",
		}

		// Act
		_, err := client.startDind(rs, nil, nil)

		// Assert
		require.ErrorContains(t, err, "inspect agentic-run-abc subnets")
		assert.Nil(t, findCall(get(), "run"), "the sidecar must not start without a clear pool")
	})

	t.Run("fails when the sidecar fails to start", func(t *testing.T) {
		// Arrange
		stubDockerRunCapture(t, client, "run")
		rs := toolRun{RunSpec: newSpec(t)}

		// Act
		_, err := client.startDind(rs, nil, nil)

		// Assert
		require.ErrorContains(t, err, "start docker sidecar")
	})
}

func Test_dindHandle_runArgs(t *testing.T) {
	identity, err := dind.NewIdentity(platform.User{UID: 1234, GID: 5678})
	require.NoError(t, err)
	handle := dindHandle{
		identity:    identity,
		container:   "agentic-docker-abc",
		runDir:      "/home/user/.agentic/dind/abc",
		addressPool: "base=10.200.0.0/16,size=24",
	}

	t.Run("hardened rootless sidecar", func(t *testing.T) {
		// Arrange
		rs := toolRun{RunSpec: sandbox.RunSpec{
			Limits: sandbox.ResourceLimits{PidsLimit: "1024", CPUs: "4", Memory: "4g"},
			Dind:   sandbox.DindSpec{Limits: sandbox.ResourceLimits{PidsLimit: "2048", CPUs: "2", Memory: "8g"}},
		}, container: "agentic-claude-abc", network: "agentic-run-abc"}

		// Act
		args := handle.runArgs(rs)

		// Assert
		assert.Contains(t, args, "--detach")
		assert.NotContains(t, args, "--rm", "a crashed sidecar must keep its logs")
		assert.Contains(t, args, "--init")
		assert.Contains(t, args, "--read-only")
		assert.Contains(t, args, "--pull=never")
		assert.Contains(t, args, "--network=agentic-run-abc")
		assert.Contains(t, args, "--network-alias=agentic-docker")
		assert.Contains(t, args, "--cap-drop=ALL")
		assert.Contains(t, args, "--cap-add=SYS_ADMIN")
		assert.Contains(t, args, "--security-opt=seccomp="+filepath.Join(handle.runDir, "seccomp.json"))
		assert.NotContains(t, args, "--security-opt=seccomp=unconfined")
		assert.NotContains(t, args, "--privileged")
		assert.Contains(t, args, "--device=/dev/net/tun")
		assert.Contains(t, args, "--pids-limit=2048", "sidecar uses its own limits, not the tool's")
		assert.Contains(t, args, "--cpus=2")
		assert.Contains(t, args, "--memory=8g")
		assert.Contains(t, args, "--label=agentic.owner=agentic-claude-abc", "an orphaned sidecar is found by its owner")
		assert.True(t, hasArgWithPrefix(args, "--label=agentic.started="))
		assert.Contains(t, args, "--user=1234:5678", "sidecar runs as the host user, like the tool container")
		assert.Contains(t, args, "--env=HOME=/home/rootless")
		assert.Contains(t, args, "--env=DOCKER_TLS_CERTDIR=/certs")
		assert.Contains(t, args, "--volume="+filepath.Join(handle.runDir, "server")+":/certs/server:ro")
		assert.Contains(t, args, "--volume="+filepath.Join(handle.runDir, "etc", "subuid")+":/etc/subuid:ro")
		assert.False(t, hasArgWithPrefix(args, "--env=HTTP_PROXY="), "no proxy env without proxy mode")
		dockerdArgs := []string{
			sidecars.DindImage,
			"--data-root=/home/rootless/.local/share/docker/data",
			"--default-address-pool=base=10.200.0.0/16,size=24",
		}
		assert.Equal(t, dockerdArgs, args[len(args)-3:], "dockerd must own its data-root to chmod it")
	})

	t.Run("mounts the CA bundle read-only when the proxy decrypts", func(t *testing.T) {
		// Arrange
		rs := toolRun{RunSpec: sandbox.RunSpec{
			Mounts: []sandbox.Mount{{
				Source:   "/tmp/run/ca-certificates.crt",
				Target:   toolimage.SystemCABundlePath,
				ReadOnly: true,
			}},
			Egress: sandbox.EgressPolicy{
				Mode: sandbox.EgressEnforce,
				CA:   testProxyCA,
			},
		}}

		// Act
		args := handle.runArgs(rs)

		// Assert
		assert.Contains(t, args, "--volume=/tmp/run/ca-certificates.crt:"+toolimage.SystemCABundlePath+":ro")
	})

	t.Run("proxy mode routes egress through the proxy", func(t *testing.T) {
		// Arrange
		rs := toolRun{
			RunSpec: sandbox.RunSpec{Egress: sandbox.EgressPolicy{Mode: sandbox.EgressEnforce}, Dind: sandbox.DindSpec{}},
		}

		// Act
		args := handle.runArgs(rs)

		// Assert
		assert.Contains(t, args, "--env=HTTPS_PROXY=http://agentic-proxy:3128")
	})
}

func Test_dindHandle_waitReady(t *testing.T) {
	client := newTestClient()

	handle := dindHandle{client: client, container: "agentic-docker-abc"}

	t.Run("returns once dockerd answers", func(t *testing.T) {
		// Arrange
		stubDockerRunCapture(t, client)

		// Act
		err := handle.waitReady(nil)

		// Assert
		assert.NoError(t, err)
	})

	t.Run("times out with logs when dockerd never answers", func(t *testing.T) {
		// Arrange
		stubTiming(t, client, func(tm *timing) { tm.dindReadyTimeout, tm.dindPollInterval = 0, 0 })
		stubDindProbe(t, client, "true")

		// Act
		err := handle.waitReady(nil)

		// Assert
		require.Error(t, err)
		assert.Contains(t, err.Error(), "did not become ready")
		assert.Contains(t, err.Error(), "failed to setup UID/GID map")
	})

	t.Run("shows log lines the container wrote to stderr", func(t *testing.T) {
		// Arrange
		stubDockerBinary(t, `case "$1" in
exec) exit 1 ;;
inspect) echo false ;;
logs) echo 'rootlesskit: no subuid' >&2 ;;
esac`)
		log := cmdlog.New()
		registry := testTools()
		set := layers.Builtin()
		realClient := New("", log, registry, set)
		handle := dindHandle{client: realClient, container: "agentic-docker-abc"}

		// Act
		err := handle.waitReady(nil)

		// Assert
		assert.EqualError(t, err, "docker sidecar exited before becoming ready:\nrootlesskit: no subuid")
	})

	t.Run("fails fast when the sidecar exits", func(t *testing.T) {
		// Arrange
		stubTiming(t, client, func(tm *timing) { tm.dindReadyTimeout = time.Hour })
		stubDindProbe(t, client, "false")

		// Act
		err := handle.waitReady(nil)

		// Assert
		assert.ErrorContains(t, err, "exited before becoming ready")
	})

	t.Run("stops waiting when interrupted", func(t *testing.T) {
		// Arrange
		stubTiming(t, client, func(tm *timing) { tm.dindReadyTimeout = time.Hour })
		stubDindProbe(t, client, "true")
		interrupt := make(chan os.Signal, 1)
		interrupt <- os.Interrupt

		// Act
		err := handle.waitReady(interrupt)

		// Assert
		assert.ErrorContains(t, err, "interrupted")
	})
}

func Test_dindHandle_toolArgs(t *testing.T) {
	// Arrange
	handle := dindHandle{runDir: "/home/user/.agentic/dind/abc"}

	// Act
	args := handle.toolArgs()

	// Assert
	assert.Equal(t, []string{
		"--env=DOCKER_HOST=tcp://agentic-docker:2376",
		"--env=DOCKER_TLS_VERIFY=1",
		"--env=DOCKER_CERT_PATH=/run/secrets/docker",
		"--env=DOCKER_CONFIG=/run/docker-config",
		"--volume=" + filepath.Join("/home/user/.agentic/dind/abc", "client") + ":/run/secrets/docker:ro",
		"--volume=" + filepath.Join("/home/user/.agentic/dind/abc", "config") + ":/run/docker-config",
	}, args)
}

func Test_workspaceMounts(t *testing.T) {
	// Arrange
	workspace := sandbox.Mount{Source: "/src/project", Target: "/workspace"}
	git := sandbox.Mount{Source: "/src/project/.git", Target: "/workspace/.git", ReadOnly: true}
	rs := sandbox.RunSpec{
		Mounts: []sandbox.Mount{
			workspace,
			{Source: "/home/user/.agentic/claude", Target: "/home/agent/.claude"},
			{Source: "maven-cache", Target: "/home/agent/.m2", Named: true},
			git,
			{Source: "/src/other", Target: "/workspace-other"},
		},
	}

	// Act
	result := workspaceMounts(rs)

	// Assert - tool home and caches stay out of the sidecar; read-only overlays stay read-only
	assert.Equal(t, []sandbox.Mount{workspace, git}, result)
}

func Test_proxyCAMount(t *testing.T) {
	bundle := sandbox.Mount{
		Source:   "/home/user/.agentic/ca/bundle.pem",
		Target:   toolimage.SystemCABundlePath,
		ReadOnly: true,
	}
	mounts := []sandbox.Mount{
		{Source: "/src/project", Target: "/workspace"},
		bundle,
	}

	t.Run("returns the bundle when the proxy decrypts", func(t *testing.T) {
		// Arrange
		rs := sandbox.RunSpec{
			Mounts: mounts,
			Egress: sandbox.EgressPolicy{CA: testProxyCA},
		}

		// Act
		mount, ok := proxyCAMount(rs)

		// Assert
		assert.True(t, ok)
		assert.Equal(t, bundle, mount)
	})

	t.Run("returns nothing without a proxy CA", func(t *testing.T) {
		// Act
		_, ok := proxyCAMount(sandbox.RunSpec{Mounts: mounts})

		// Assert
		assert.False(t, ok)
	})
}

func Test_dindClientConfig(t *testing.T) {
	logins := []sandbox.RegistryLogin{{
		Host:        "registry.example.test",
		Username:    "robot$test",
		Placeholder: "test-placeholder",
	}}

	t.Run("sets the proxy and logins", func(t *testing.T) {
		// Arrange
		rs := sandbox.RunSpec{Egress: sandbox.EgressPolicy{Mode: sandbox.EgressEnforce}}

		// Act
		config := dindClientConfig(rs, logins)

		// Assert
		assert.Equal(t, sandbox.DockerConfig{
			ProxyURL: "http://agentic-proxy:3128",
			NoProxy:  "localhost,127.0.0.1",
			Logins:   logins,
		}, config)
	})

	t.Run("is empty without a proxy and logins", func(t *testing.T) {
		// Act
		config := dindClientConfig(sandbox.RunSpec{}, nil)

		// Assert
		assert.True(t, config.Empty())
	})
}

func Test_writeDindClientConfig(t *testing.T) {
	t.Run("creates an empty dir for an empty config", func(t *testing.T) {
		// Arrange
		dir := filepath.Join(t.TempDir(), "config")

		// Act
		err := writeDindClientConfig(dir, sandbox.DockerConfig{})

		// Assert
		require.NoError(t, err)
		assert.DirExists(t, dir)
		assert.NoFileExists(t, filepath.Join(dir, "config.json"))
	})

	t.Run("writes the config", func(t *testing.T) {
		// Arrange
		dir := filepath.Join(t.TempDir(), "config")
		config := sandbox.DockerConfig{ProxyURL: "http://proxy.example.test:3128"}
		want, err := config.JSON()
		require.NoError(t, err)

		// Act
		err = writeDindClientConfig(dir, config)

		// Assert
		require.NoError(t, err)
		content, readErr := os.ReadFile(filepath.Join(dir, "config.json"))
		require.NoError(t, readErr)
		assert.Equal(t, string(want), string(content))
	})
}

func Test_newDindHandle(t *testing.T) {
	// Arrange
	client := newTestClient()
	toolHome := t.TempDir()

	// Act
	handle, err := client.newDindHandle(toolRun{
		RunSpec: sandbox.RunSpec{
			RunID:    testRunID,
			User:     &testUser,
			ToolHome: toolHome,
		},
	})

	// Assert
	require.NoError(t, err)
	assert.Equal(t, "agentic-docker-"+string(testRunID), handle.container)
	assert.Equal(t, filepath.Join(toolHome, dindDirName, string(testRunID)), handle.runDir)
	assert.Equal(t, dryRunAddressPoolPlaceholder, handle.addressPool, "only startDind knows the run network's subnets")
}

func Test_Client_dryRunDind(t *testing.T) {
	client := newTestClient()

	t.Run("prints the sidecar and makes no docker calls or files", func(t *testing.T) {
		// Arrange
		calls := stubDockerRunCapture(t, client)
		toolHome := t.TempDir()
		rs := toolRun{
			RunSpec: sandbox.RunSpec{
				RunID:    testRunID,
				User:     &testUser,
				ToolHome: toolHome,
				Dind:     sandbox.DindSpec{Enabled: true},
			},
		}

		// Act
		args, err := client.dryRunDind(rs)

		// Assert
		require.NoError(t, err)
		assert.NotEmpty(t, args)
		assert.Empty(t, calls(), "a dry run must not invoke docker")
		assert.NoDirExists(t, filepath.Join(toolHome, dindDirName), "a dry run must not write certs")
	})
}
