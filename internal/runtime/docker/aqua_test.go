package docker

import (
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildAquaImage(t *testing.T) {
	client := newTestClient()

	t.Run("builds the aqua dockerfile with the aqua tool label without progress output", func(t *testing.T) {
		// Arrange
		var args []string
		var dockerfile string
		stubDockerRun(t, client, func(a ...string) (string, error) {
			args = a
			for _, x := range a {
				if path, ok := strings.CutPrefix(x, "--file="); ok {
					file, err := os.ReadFile(path)
					require.NoError(t, err)
					dockerfile = string(file)
				}
			}
			return "build log", nil
		})

		// Act
		err := client.BuildAquaImage("agentic-aqua", tools.BuildOptions{})

		// Assert
		require.NoError(t, err)
		assert.Contains(t, args, "--tag=agentic-aqua")
		assert.Contains(t, args, "--label="+LabelTool+"=aqua")
		assert.Contains(t, dockerfile, "ARG AQUA_VERSION="+tools.DefaultVersions.Aqua)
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

	t.Run("pipes the config in and splits the updated config from aqua's log", func(t *testing.T) {
		// Arrange
		var input string
		stubDockerRunWithStdin(t, client, func(r io.Reader, _ ...string) (string, error) {
			data, err := io.ReadAll(r)
			require.NoError(t, err)
			input = string(data)
			return "updated\n" + aquaLogMarker + "\nwarning\n", nil
		})

		// Act
		updated, log, err := client.AquaUpdate("agentic-aqua", "config")

		// Assert
		require.NoError(t, err)
		assert.Equal(t, "updated\n", updated)
		assert.Equal(t, "warning\n", log)
		assert.Equal(t, "config", input)
	})

	t.Run("output without the log marker is refused", func(t *testing.T) {
		// Arrange
		stubDockerRunWithStdin(t, client, func(io.Reader, ...string) (string, error) { return "garbage", nil })

		// Act
		_, _, err := client.AquaUpdate("agentic-aqua", "config")

		// Assert
		require.EqualError(t, err, "aqua update: unexpected output: garbage")
	})

	t.Run("failure points at GitHub access", func(t *testing.T) {
		// Arrange
		stubDockerRunWithStdinCapture(t, client, errors.New("boom"))

		// Act
		_, _, err := client.AquaUpdate("agentic-aqua", "config")

		// Assert
		require.EqualError(t, err, "aqua update failed; check that GitHub is reachable, or set GITHUB_TOKEN if rate-limited: boom")
	})
}

func Test_aquaUpdateArgs(t *testing.T) {
	t.Run("runs hardened with writes only to a tmpfs", func(t *testing.T) {
		// Arrange
		t.Setenv("GITHUB_TOKEN", "")

		// Act
		args := aquaUpdateArgs("agentic-aqua", testUser)

		// Assert
		assert.Equal(t, []string{"run", "--rm", "--interactive", "--read-only"}, args[:4])
		for _, want := range []string{
			"--cap-drop=ALL",
			"--security-opt=no-new-privileges:true",
			"--user=1000:1000",
			"--tmpfs=" + tools.AquaWorkDir,
		} {
			assert.Contains(t, args, want)
		}
		assert.NotContains(t, args, "--env=GITHUB_TOKEN")
		assert.Equal(t, []string{"agentic-aqua", "sh", "-c", aquaUpdateScript}, args[len(args)-4:])
	})

	t.Run("passes GITHUB_TOKEN by name only", func(t *testing.T) {
		// Arrange
		t.Setenv("GITHUB_TOKEN", "test-secret")

		// Act
		args := aquaUpdateArgs("agentic-aqua", testUser)

		// Assert
		assert.Contains(t, args, "--env=GITHUB_TOKEN")
		assert.NotContains(t, strings.Join(args, " "), "test-secret")
	})
}
