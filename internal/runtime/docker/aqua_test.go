package docker

import (
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/image/tools"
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
		err := client.BuildAquaImage("agentic-aqua", tools.BuildOptions{})

		// Assert
		require.NoError(t, err)
		assert.Contains(t, args, "--tag=agentic-aqua")
		assert.Contains(t, args, "--label="+labelTool+"=aqua")
	})

	t.Run("build failure is wrapped", func(t *testing.T) {
		// Arrange
		stubDockerRunFixed(t, client, "", errors.New("boom"))

		// Act
		err := client.BuildAquaImage("agentic-aqua", tools.BuildOptions{})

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
			name:        "pipes the config in and splits the updated config from aqua's log",
			out:         "updated\n" + aquaLogMarker + "\nwarning\n",
			wantUpdated: "updated\n",
			wantLog:     "warning\n",
		},
		{
			name:    "output without the log marker is refused",
			out:     "garbage",
			wantErr: "aqua update: unexpected output: garbage",
		},
		{
			name:    "failure points at GitHub access",
			runErr:  errors.New("boom"),
			wantErr: "aqua failed; check that GitHub is reachable, or set GITHUB_TOKEN if rate-limited: boom",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			var input string
			stubDockerRunWithStdin(t, client, func(r io.Reader, _ ...string) (string, error) {
				data, err := io.ReadAll(r)
				require.NoError(t, err)
				input = string(data)
				return tc.out, tc.runErr
			})

			// Act
			updated, log, err := client.AquaUpdate("agentic-aqua", "config")

			// Assert
			assert.Equal(t, "config", input)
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
	// Arrange
	client := newTestClient()
	calls := stubDockerRunWithStdinCapture(t, client, nil)

	// Act
	_, err := client.AquaList("agentic-aqua", "config")

	// Assert
	require.NoError(t, err)
	args := calls()[0].args
	assert.Equal(t, []string{aquaOutputScript, "aqua", "list"}, args[len(args)-3:])
	assert.Equal(t, "config", string(calls()[0].input))
}

func TestClient_AquaDescribe(t *testing.T) {
	// Arrange
	client := newTestClient()
	calls := stubDockerRunWithStdinCapture(t, client, nil)

	// Act
	_, err := client.AquaDescribe("agentic-aqua", "config", []string{"cli/cli", "helm/helm"})

	// Assert
	require.NoError(t, err)
	args := calls()[0].args
	assert.Equal(t, []string{aquaOutputScript, "aqua", "generate", "--detail", "cli/cli", "helm/helm"}, args[len(args)-6:])
}

func Test_aquaRunArgs(t *testing.T) {
	t.Run("runs hardened with writes only to a tmpfs", func(t *testing.T) {
		// Arrange
		t.Setenv("GITHUB_TOKEN", "")

		// Act
		args := aquaRunArgs("agentic-aqua", testUser, "script", "list")

		// Assert
		assert.Equal(t, []string{"run", "--rm", "--interactive", "--read-only"}, args[:4])
		for _, want := range []string{
			"--cap-drop=ALL",
			"--security-opt=no-new-privileges:true",
			"--user=1000:1000",
			"--tmpfs=" + tools.AquaWorkDir + ":mode=1777",
		} {
			assert.Contains(t, args, want)
		}
		assert.NotContains(t, args, "--env=GITHUB_TOKEN")
		assert.Equal(t, []string{"agentic-aqua", "sh", "-c", "script", "aqua", "list"}, args[len(args)-6:])
	})

	t.Run("passes GITHUB_TOKEN by name only", func(t *testing.T) {
		// Arrange
		t.Setenv("GITHUB_TOKEN", "test-secret")

		// Act
		args := aquaRunArgs("agentic-aqua", testUser, "script")

		// Assert
		assert.Contains(t, args, "--env=GITHUB_TOKEN")
		assert.NotContains(t, strings.Join(args, " "), "test-secret")
	})
}
