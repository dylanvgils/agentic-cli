package microsandbox

import (
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/infra/cmdlog"
	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams/iostreamstest"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNew(t *testing.T) {
	// Arrange
	log := cmdlog.New()
	tools := testTools()

	// Act
	client := New(log, tools)

	// Assert
	assert.Equal(t, newExecRunner(log), client.runner)
	assert.Same(t, tools, client.tools)
}

func TestClient_Capabilities(t *testing.T) {
	for _, tc := range []struct {
		name         string
		agenticProxy bool
		want         sandbox.Capabilities
	}{
		{
			name: "native reports msb's own",
			want: sandbox.Capabilities{
				Features: sandbox.Features{
					Proxy:               true,
					Dind:                true,
					CredentialInjection: true,
					PortsWithProxy:      true,
					ProxyIntegrations:   true,
				},
				Isolation: sandbox.Isolation{Boundary: sandbox.BoundaryVM},
			},
		},
		{
			name:         "agentic-proxy adds monitor, path rules and proxy egress and injection",
			agenticProxy: true,
			want: sandbox.Capabilities{
				Features: sandbox.Features{
					Proxy:               true,
					ProxyMonitor:        true,
					Dind:                true,
					CredentialInjection: true,
					PortsWithProxy:      true,
					PathRules:           true,
					ProxyIntegrations:   true,
				},
				Isolation: sandbox.Isolation{
					Boundary:            sandbox.BoundaryVM,
					CredentialsViaProxy: true,
					EgressViaProxy:      true,
				},
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			client := newTestClient(&fakeRunner{})

			// Act
			caps := client.Capabilities(tc.agenticProxy)

			// Assert
			assert.Equal(t, tc.want, caps)
		})
	}
}

func TestClient_Available(t *testing.T) {
	t.Run("nil when msb is on PATH", func(t *testing.T) {
		// Arrange
		stubMsb(t, "true")
		client := newTestClient(&fakeRunner{})

		// Act
		err := client.Available()

		// Assert
		assert.NoError(t, err)
	})

	t.Run("install hint when msb is missing", func(t *testing.T) {
		// Arrange
		t.Setenv("PATH", t.TempDir())
		client := newTestClient(&fakeRunner{})

		// Act
		err := client.Available()

		// Assert
		assert.ErrorIs(t, err, errNotInstalled)
	})
}

func TestClient_Version(t *testing.T) {
	t.Run("parses the version from msb --version", func(t *testing.T) {
		// Arrange
		client, args := stubRun("msb 0.2.6\n", nil)

		// Act
		result, err := client.Version()

		// Assert
		require.NoError(t, err)
		assert.Equal(t, "0.2.6", result)
		assert.Equal(t, []string{"--version"}, *args)
	})

	t.Run("msb error propagates", func(t *testing.T) {
		// Arrange
		client, _ := stubRun("", errNotInstalled)

		// Act
		_, err := client.Version()

		// Assert
		require.ErrorIs(t, err, errNotInstalled)
	})

	t.Run("output without a version errors", func(t *testing.T) {
		// Arrange
		client, _ := stubRun("msb\n", nil)

		// Act
		_, err := client.Version()

		// Assert
		require.Error(t, err)
	})
}

func Test_execRunner_RunInteractive(t *testing.T) {
	// Arrange
	stubMsb(t, `echo "$EXAMPLE_TOKEN"`)
	var err error

	// Act
	out := iostreamstest.CaptureOut(t, func() {
		err = newExecRunner(cmdlog.New()).RunInteractive([]string{"EXAMPLE_TOKEN=test-secret"}, "run", "img")
	})

	// Assert
	require.NoError(t, err)
	assert.Equal(t, "test-secret\n", out)
}
