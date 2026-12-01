package docker

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams/iostreamstest"
	"github.com/dylanvgils/agentic-cli/internal/network/proxy"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClient_StartPublishedProxy(t *testing.T) {
	client := newTestClient()
	stubProxyReadyTimeout(t, client)
	newSpec := func(t *testing.T) sandbox.RunSpec {
		return sandbox.RunSpec{
			RunID:    testRunID,
			User:     &testUser,
			ToolHome: t.TempDir(),
			Egress:   sandbox.EgressPolicy{Mode: sandbox.EgressEnforce},
		}
	}

	t.Run("publishes the proxy on loopback with a token only its env file holds", func(t *testing.T) {
		// Arrange
		stubRunTempDir(t)
		calls, tokenFile := stubPublishedProxyDocker(t, client, "unix:///var/run/docker.sock")
		spec := newSpec(t)

		// Act
		published, err := client.StartPublishedProxy(spec, filepath.Join(t.TempDir(), "proxy_abc.jsonl"), sandbox.RuntimeMicrosandbox)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, "49153", published.Port)
		assert.Regexp(t, `^[0-9a-f]{64}$`, published.Token)
		create := findCall(calls(), "create")
		assert.Contains(t, create, "--network="+networkName)
		assert.Contains(t, create, "--publish=127.0.0.1::3128")
		assert.Contains(t, create, "--label="+labelOwner+"="+pidOwner(sandbox.RuntimeMicrosandbox, os.Getpid()))
		assert.Contains(t, create, "--label="+sandbox.LabelRun+"="+string(testRunID))
		assert.False(t, hasArgWithPrefix(create, "--network-alias"), "no run network to alias on")
		assert.False(t, hasArgWithPrefix(create, "--env="+proxy.EnvClientNets), "the token admits clients instead")
		assert.NotContains(t, strings.Join(create, " "), published.Token)
		path, content := tokenFile()
		assert.Equal(t, filepath.Join(sandbox.RunTempDir(testRunID), tokenFileName), path)
		assert.Equal(t, proxy.EnvAuthToken+"="+published.Token+"\n", content)
		assert.NoFileExists(t, path, "removed once the container is created")
		assert.Nil(t, findCall(calls(), "network", "connect"), "already on the egress network")
	})

	t.Run("returns the CA and placeholders with credentials", func(t *testing.T) {
		// Arrange
		stubRunTempDir(t)
		stubPublishedProxyDocker(t, client, "unix:///var/run/docker.sock")
		stubDockerRunWithStdinCapture(t, client, nil)
		spec := newSpec(t)
		spec.Credentials = testCredentials

		// Act
		published, err := client.StartPublishedProxy(spec, filepath.Join(t.TempDir(), "proxy_abc.jsonl"), sandbox.RuntimeMicrosandbox)

		// Assert
		require.NoError(t, err)
		assert.NotEmpty(t, published.CAPEM)
		require.Len(t, published.Env, 1)
		assert.Regexp(t, `^EXAMPLE_API_KEY=agentic-[0-9a-f]{24}$`, published.Env[0])
	})

	t.Run("refuses an invalid run id before touching Docker", func(t *testing.T) {
		// Arrange
		calls, _ := stubPublishedProxyDocker(t, client, "unix:///var/run/docker.sock")
		spec := newSpec(t)
		spec.RunID = "../x"

		// Act
		_, err := client.StartPublishedProxy(spec, filepath.Join(t.TempDir(), "proxy_abc.jsonl"), sandbox.RuntimeMicrosandbox)

		// Assert
		require.EqualError(t, err, `invalid run id "../x"`)
		assert.Empty(t, calls())
	})

	t.Run("stop tears its run down", func(t *testing.T) {
		// Arrange
		stubRunTempDir(t)
		calls, _ := stubPublishedProxyDocker(t, client, "unix:///var/run/docker.sock")
		published, err := client.StartPublishedProxy(newSpec(t), filepath.Join(t.TempDir(), "proxy_abc.jsonl"), sandbox.RuntimeMicrosandbox)
		require.NoError(t, err)

		// Act
		published.Stop()

		// Assert
		assert.NotNil(t, findCall(calls(), runContainersArgs(testRunID)...))
	})

	t.Run("tears its run down when its port can't be read", func(t *testing.T) {
		// Arrange
		stubRunTempDir(t)
		calls, _ := stubPublishedProxyDocker(t, client, "unix:///var/run/docker.sock", "port")

		// Act
		_, err := client.StartPublishedProxy(newSpec(t), filepath.Join(t.TempDir(), "proxy_abc.jsonl"), sandbox.RuntimeMicrosandbox)

		// Assert
		require.ErrorContains(t, err, "read the proxy's published port")
		assert.NotNil(t, findCall(calls(), runContainersArgs(testRunID)...))
	})

	t.Run("refuses a remote Docker context before creating anything", func(t *testing.T) {
		// Arrange
		calls, _ := stubPublishedProxyDocker(t, client, "tcp://docker.example.test:2376")

		// Act
		_, err := client.StartPublishedProxy(newSpec(t), filepath.Join(t.TempDir(), "proxy_abc.jsonl"), sandbox.RuntimeMicrosandbox)

		// Assert
		require.ErrorContains(t, err, "isn't on this machine")
		assert.Nil(t, findCall(calls(), "create"))
	})
}

func TestClient_DryRunPublishedProxy(t *testing.T) {
	// Arrange
	client := newTestClient()
	calls, _ := stubPublishedProxyDocker(t, client, "unix:///var/run/docker.sock")
	spec := sandbox.RunSpec{
		RunID:       testRunID,
		User:        &testUser,
		ToolHome:    t.TempDir(),
		Egress:      sandbox.EgressPolicy{Mode: sandbox.EgressEnforce},
		Credentials: testCredentials,
	}

	// Act
	var published PublishedProxy
	out := iostreamstest.CaptureOut(t, func() {
		var err error
		published, err = client.DryRunPublishedProxy(spec, filepath.Join(t.TempDir(), "proxy_abc.jsonl"), sandbox.RuntimeMicrosandbox)
		require.NoError(t, err)
	})

	// Assert
	assert.Equal(t, dryRunPortPlaceholder, published.Port)
	assert.Contains(t, out, "--env-file="+dryRunTokenFilePlaceholder)
	assert.Contains(t, out, "--publish=127.0.0.1::3128")
	assert.NotContains(t, out, "test-secret")
	assert.Empty(t, calls())
}

func Test_proxyHandle_printedProxy(t *testing.T) {
	client := newTestClient()

	for _, tc := range []struct {
		name   string
		rules  []sandbox.AllowRule
		wantCA []byte
	}{
		{
			name:   "has a CA placeholder when the proxy decrypts",
			rules:  []sandbox.AllowRule{{Host: "raw.example.test", Paths: []string{"/org/repo/**"}}},
			wantCA: []byte(dryRunCAPlaceholder),
		},
		{
			name:   "has no CA when the proxy only tunnels",
			rules:  []sandbox.AllowRule{{Host: "example.test"}},
			wantCA: nil,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			rs := toolRun{RunSpec: sandbox.RunSpec{
				User: &testUser,
				Egress: sandbox.EgressPolicy{
					Rules:        tc.rules,
					Integrations: []string{"maven"},
				},
			}}
			h := newTestProxyHandle(t, client, rs)

			// Act
			published := h.printedProxy()

			// Assert
			assert.Equal(t, PublishedProxy{
				Port:  dryRunPortPlaceholder,
				Token: dryRunTokenPlaceholder,
				CAPEM: tc.wantCA,
			}, published, "no integration env, as it names the sidecar alias")
		})
	}
}

func Test_parsePublishedPort(t *testing.T) {
	t.Run("reads the first line's port", func(t *testing.T) {
		// Act
		port, err := parsePublishedPort("127.0.0.1:49153\n[::1]:49154\n")

		// Assert
		require.NoError(t, err)
		assert.Equal(t, "49153", port)
	})

	t.Run("refuses output without a valid port", func(t *testing.T) {
		for _, out := range []string{"", "127.0.0.1:", "127.0.0.1:http", "127.0.0.1:" + strconv.Itoa(70000)} {
			// Act
			_, err := parsePublishedPort(out)

			// Assert
			assert.ErrorContains(t, err, "unexpected docker port output", out)
		}
	})
}
