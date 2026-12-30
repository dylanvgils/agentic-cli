package docker

import (
	"io"
	"strings"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/image/layers"
	"github.com/dylanvgils/agentic-cli/internal/infra/cmdlog"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNew(t *testing.T) {
	// Arrange
	log := cmdlog.New()
	tools := testTools()
	set := layers.Builtin()

	// Act
	client := New("prod", log, tools, set)

	// Assert
	assert.Equal(t, "prod", client.Context())
	assert.Equal(t, newExecRunner(log), client.runner)
	assert.Equal(t, defaultTiming(), client.timing)
	assert.Same(t, tools, client.tools)
	assert.Same(t, set, client.layers)
}

func TestClient_UseContext(t *testing.T) {
	// Arrange
	client := newTestClient()
	client.context = "dev"

	// Act
	client.UseContext("prod")

	// Assert
	assert.Equal(t, "prod", client.Context())
}

func TestClient_Capabilities(t *testing.T) {
	// Arrange
	client := newTestClient()

	// Act
	caps := client.Capabilities()

	// Assert
	assert.Equal(t, sandbox.Capabilities{
		Features: sandbox.Features{
			Proxy:               true,
			ProxyMonitor:        true,
			Dind:                true,
			DindLimits:          true,
			CredentialInjection: true,
			PullOnlyCredentials: true,
			PathRules:           true,
			ProxyIntegrations:   true,
			PidsLimit:           true,
		},
		Isolation: sandbox.Isolation{
			Boundary:            sandbox.BoundaryContainer,
			ReadOnlyRoot:        true,
			DropsPrivileges:     true,
			CredentialsViaProxy: true,
			EgressViaProxy:      true,
		},
	}, caps)
}

func TestClient_run(t *testing.T) {
	// Arrange
	client := newTestClient()
	var got []string
	stubDockerRun(t, client, func(args ...string) (string, error) {
		got = args
		return "out", nil
	})
	client.context = "prod"

	// Act
	out, err := client.run("images", "--quiet")

	// Assert
	require.NoError(t, err)
	assert.Equal(t, "out", out)
	assert.Equal(t, []string{"--context", "prod", "images", "--quiet"}, got)
}

func TestClient_runWithStdin(t *testing.T) {
	// Arrange
	client := newTestClient()
	get := stubDockerRunWithStdinCapture(t, client, nil)
	client.context = "prod"

	// Act
	_, err := client.runWithStdin(strings.NewReader("hello"), "build", "-")

	// Assert
	require.NoError(t, err)
	assert.Equal(t, []dockerStdinCall{{args: []string{"--context", "prod", "build", "-"}, input: []byte("hello")}}, get())
}

func TestClient_runInteractive(t *testing.T) {
	// Arrange
	client := newTestClient()
	get := stubRunInteractive(t, client)
	client.context = "prod"

	// Act
	err := client.runInteractive("run", "img")

	// Assert - attached to the terminal, not as progress
	require.NoError(t, err)
	assert.Equal(t, []string{"--context", "prod", "run", "img"}, get())
	assert.False(t, fakeOf(client).progress)
}

func TestClient_runProgress(t *testing.T) {
	// Arrange
	client := newTestClient()
	get := stubRunInteractive(t, client)
	client.context = "prod"

	// Act
	err := client.runProgress("pull", "img")

	// Assert
	require.NoError(t, err)
	assert.Equal(t, []string{"--context", "prod", "pull", "img"}, get())
	assert.True(t, fakeOf(client).progress)
}

func TestClient_stream(t *testing.T) {
	// Arrange
	client := newTestClient()
	var got []string
	fakeOf(client).stream = func(w io.Writer, args ...string) error {
		got = args
		_, err := io.WriteString(w, "tar")
		return err
	}
	client.context = "prod"
	var out strings.Builder

	// Act
	err := client.stream(&out, "save", "img")

	// Assert
	require.NoError(t, err)
	assert.Equal(t, "tar", out.String())
	assert.Equal(t, []string{"--context", "prod", "save", "img"}, got)
}

func TestClient_logs(t *testing.T) {
	// Arrange
	client := newTestClient()
	var got []string
	stubDockerRun(t, client, func(args ...string) (string, error) {
		got = args
		return "ready\n", nil
	})
	client.context = "prod"

	// Act
	out, err := client.logs("--tail=20", "agentic-proxy-abc")

	// Assert
	require.NoError(t, err)
	assert.Equal(t, "ready\n", out)
	assert.Equal(t, []string{"--context", "prod", "logs", "--tail=20", "agentic-proxy-abc"}, got)
}

func Test_defaultTiming(t *testing.T) {
	// Act
	timing := defaultTiming()

	// Assert
	assert.Greater(t, timing.sidecarOrphanGrace, timing.dindReadyTimeout, "a starting run's sidecars must outlast its readiness wait")
}
