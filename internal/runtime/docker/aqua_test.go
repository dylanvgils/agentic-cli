package docker

import (
	"errors"
	"strings"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/image/sidecars"
	"github.com/dylanvgils/agentic-cli/internal/image/toolimage"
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
		err := client.BuildAquaImage(toolimage.BuildOptions{})

		// Assert
		require.NoError(t, err)
		assert.Contains(t, args, "--tag="+sidecars.AquaImage)
		assert.Contains(t, args, "--label="+labelTool+"=aqua")
	})

	t.Run("build failure is wrapped", func(t *testing.T) {
		// Arrange
		stubDockerRunFixed(t, client, "", errors.New("boom"))

		// Act
		err := client.BuildAquaImage(toolimage.BuildOptions{})

		// Assert
		require.EqualError(t, err, "aqua image (downloads aqua from GitHub; check that it is reachable): boom")
	})
}

func TestClient_RunAqua(t *testing.T) {
	for _, tc := range []struct {
		name      string
		token     redact.String
		runErr    error
		wantInput string
		wantErr   string
	}{
		{
			name:      "pipes an empty token line and the config in and runs the command",
			wantInput: "\nconfig",
		},
		{
			name:      "passes a token as stdin's first line, never in the args",
			token:     "test-secret",
			wantInput: "test-secret\nconfig",
		},
		{
			name:      "failure points at GitHub access",
			runErr:    errors.New("boom"),
			wantInput: "\nconfig",
			wantErr:   "aqua failed; check that GitHub is reachable, or store a token with agentic secret set github-public: boom",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			client := newTestClient()
			calls := stubDockerRunWithStdinCapture(t, client, tc.runErr)

			// Act
			_, err := client.RunAqua(tc.token, "config", sidecars.AquaRun, "generate", "--detail", "cli/cli")

			// Assert
			call := calls()[0]
			assert.Equal(t, []string{sidecars.AquaRun, "generate", "--detail", "cli/cli"}, call.args[len(call.args)-4:])
			assert.Equal(t, tc.wantInput, string(call.input))
			assert.NotContains(t, strings.Join(call.args, " "), "test-secret")
			assert.NotContains(t, strings.Join(call.args, " "), "--env")
			if tc.wantErr != "" {
				require.EqualError(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
		})
	}

	t.Run("refuses a multi-line token", func(t *testing.T) {
		// Arrange
		client := newTestClient()
		calls := stubDockerRunWithStdinCapture(t, client, nil)

		// Act
		_, err := client.RunAqua("test-secret\nextra", "config", sidecars.AquaRun, "list")

		// Assert
		require.EqualError(t, err, "aqua: the GitHub token must be a single line")
		assert.Empty(t, calls())
	})
}

func Test_aquaRunArgs(t *testing.T) {
	// Act
	args := aquaRunArgs(testUser, sidecars.AquaRun, "list")

	// Assert
	hardened := hardenedRunArgs(testUser)
	assert.Equal(t, hardened, args[:len(hardened)])
	assert.Contains(t, args, "--interactive")
	assert.Contains(t, args, "--tmpfs="+sidecars.AquaWorkDir+":mode=1777")
	assert.Equal(t, []string{sidecars.AquaImage, sidecars.AquaRun, "list"}, args[len(args)-3:])
}
