package docker

import (
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/infra/redact"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildAquaImage(t *testing.T) {
	client := newTestClient()

	t.Run("tags the image with the aqua tool label", func(t *testing.T) {
		// Arrange
		var args []string
		stubDockerRun(t, client, func(a ...string) (string, error) {
			args = a
			return "build log", nil
		})

		// Act
		err := client.BuildAquaImage(tools.BuildOptions{})

		// Assert
		require.NoError(t, err)
		assert.Contains(t, args, "--tag="+tools.AquaImage)
		assert.Contains(t, args, "--label="+labelTool+"=aqua")
	})

	t.Run("build failure is wrapped", func(t *testing.T) {
		// Arrange
		stubDockerRunFixed(t, client, "", errors.New("boom"))

		// Act
		err := client.BuildAquaImage(tools.BuildOptions{})

		// Assert
		require.EqualError(t, err, "aqua image (downloads aqua from GitHub; check that it is reachable): boom")
	})
}

func TestClient_AquaUpdate(t *testing.T) {
	client := newTestClient()

	for _, tc := range []struct {
		name        string
		out         string
		runErr      error
		wantUpdated string
		wantLog     string
		wantErr     string
	}{
		{
			name:        "runs the update script on the config and splits its output",
			out:         "updated\n--- agentic: aqua log ---\nwarning\n",
			wantUpdated: "updated\n",
			wantLog:     "warning\n",
		},
		{
			name:    "failure points at GitHub access",
			runErr:  errors.New("boom"),
			wantErr: "aqua failed; check that GitHub is reachable, or store a token with agentic secret set aqua: boom",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			var input string
			var args []string
			stubDockerRunWithStdin(t, client, func(r io.Reader, a ...string) (string, error) {
				data, err := io.ReadAll(r)
				require.NoError(t, err)
				input = string(data)
				args = a
				return tc.out, tc.runErr
			})

			// Act
			updated, log, err := client.AquaUpdate("", "config")

			// Assert
			assert.Equal(t, "\nconfig", input)
			assert.Equal(t, tools.AquaUpdate, args[len(args)-1])
			if tc.wantErr != "" {
				require.EqualError(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.wantUpdated, updated)
			assert.Equal(t, tc.wantLog, log)
		})
	}
}

func TestClient_AquaList(t *testing.T) {
	for _, tc := range []struct {
		name      string
		token     redact.String
		wantInput string
	}{
		{
			name:      "pipes an empty token line and the config in and runs aqua list",
			wantInput: "\nconfig",
		},
		{
			name:      "passes a token as stdin's first line, never in the args",
			token:     "test-secret",
			wantInput: "test-secret\nconfig",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			client := newTestClient()
			calls := stubDockerRunWithStdinCapture(t, client, nil)

			// Act
			_, err := client.AquaList(tc.token, "config")

			// Assert
			require.NoError(t, err)
			call := calls()[0]
			assert.Equal(t, []string{tools.AquaRun, "list"}, call.args[len(call.args)-2:])
			assert.Equal(t, tc.wantInput, string(call.input))
			assert.NotContains(t, strings.Join(call.args, " "), "test-secret")
			assert.NotContains(t, strings.Join(call.args, " "), "--env")
		})
	}

	t.Run("refuses a multi-line token", func(t *testing.T) {
		// Arrange
		client := newTestClient()
		calls := stubDockerRunWithStdinCapture(t, client, nil)

		// Act
		_, err := client.AquaList("test-secret\nextra", "config")

		// Assert
		require.EqualError(t, err, "aqua: the GitHub token must be a single line")
		assert.Empty(t, calls())
	})
}

func TestClient_AquaDescribe(t *testing.T) {
	// Arrange
	client := newTestClient()
	calls := stubDockerRunWithStdinCapture(t, client, nil)

	// Act
	_, err := client.AquaDescribe("", "config", []string{"cli/cli", "helm/helm"})

	// Assert
	require.NoError(t, err)
	args := calls()[0].args
	assert.Equal(t, []string{tools.AquaRun, "generate", "--detail", "cli/cli", "helm/helm"}, args[len(args)-5:])
}

func Test_aquaRunArgs(t *testing.T) {
	// Act
	args := aquaRunArgs(testUser, tools.AquaRun, "list")

	// Assert
	hardened := hardenedRunArgs(testUser)
	assert.Equal(t, hardened, args[:len(hardened)])
	assert.Contains(t, args, "--interactive")
	assert.Contains(t, args, "--tmpfs="+tools.AquaWorkDir+":mode=1777")
	assert.Equal(t, []string{tools.AquaImage, tools.AquaRun, "list"}, args[len(args)-3:])
}
