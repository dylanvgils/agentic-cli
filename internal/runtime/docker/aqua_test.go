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
			stubDockerRunWithEnv(t, client, func(r io.Reader, _ []string, _ ...string) (string, error) {
				data, err := io.ReadAll(r)
				require.NoError(t, err)
				input = string(data)
				return tc.out, tc.runErr
			})

			// Act
			updated, log, err := client.AquaUpdate("agentic-aqua", "", "config")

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
	t.Run("pipes the config in without a token", func(t *testing.T) {
		// Arrange
		client := newTestClient()
		calls := stubDockerRunWithEnvCapture(t, client)

		// Act
		_, err := client.AquaList("agentic-aqua", "", "config")

		// Assert
		require.NoError(t, err)
		args := calls()[0].args
		assert.Equal(t, []string{"agentic-aqua", tools.AquaRun, "list"}, args[len(args)-3:])
		assert.Equal(t, "config", string(calls()[0].input))
		assert.Empty(t, calls()[0].env)
		assert.NotContains(t, args, "--env=GITHUB_TOKEN")
	})

	t.Run("passes a token through docker's env, never its args", func(t *testing.T) {
		// Arrange
		client := newTestClient()
		calls := stubDockerRunWithEnvCapture(t, client)

		// Act
		_, err := client.AquaList("agentic-aqua", "test-secret", "config")

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []string{"GITHUB_TOKEN=test-secret"}, calls()[0].env)
		assert.Contains(t, calls()[0].args, "--env=GITHUB_TOKEN")
		assert.NotContains(t, strings.Join(calls()[0].args, " "), "test-secret")
	})
}

func TestClient_AquaDescribe(t *testing.T) {
	// Arrange
	client := newTestClient()
	calls := stubDockerRunWithEnvCapture(t, client)

	// Act
	_, err := client.AquaDescribe("agentic-aqua", "", "config", []string{"cli/cli", "helm/helm"})

	// Assert
	require.NoError(t, err)
	args := calls()[0].args
	assert.Equal(t, []string{tools.AquaRun, "generate", "--detail", "cli/cli", "helm/helm"}, args[len(args)-5:])
}

func Test_aquaRunArgs(t *testing.T) {
	t.Run("runs hardened with writes only to a tmpfs", func(t *testing.T) {
		// Act
		args := aquaRunArgs("agentic-aqua", testUser, nil, tools.AquaRun, "list")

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
		assert.Equal(t, []string{"agentic-aqua", tools.AquaRun, "list"}, args[len(args)-3:])
	})

	t.Run("passes env by name", func(t *testing.T) {
		// Act
		args := aquaRunArgs("agentic-aqua", testUser, []string{"GITHUB_TOKEN=test-secret"}, tools.AquaUpdate)

		// Assert
		assert.Contains(t, args, "--env=GITHUB_TOKEN")
	})
}

func Test_aquaEnv(t *testing.T) {
	for _, tc := range []struct {
		name  string
		token string
		want  []string
	}{
		{
			name:  "hands a token over as GITHUB_TOKEN",
			token: "test-secret",
			want:  []string{"GITHUB_TOKEN=test-secret"},
		},
		{
			name: "is empty without a token",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			got := aquaEnv(tc.token)

			// Assert
			assert.Equal(t, tc.want, got)
		})
	}
}

func Test_envNameArgs(t *testing.T) {
	// Act
	args := envNameArgs([]string{"GITHUB_TOKEN=test-secret", "EXAMPLE=value"})

	// Assert
	assert.Equal(t, []string{"--env=GITHUB_TOKEN", "--env=EXAMPLE"}, args)
}
