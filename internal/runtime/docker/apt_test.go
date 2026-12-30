package docker

import (
	"fmt"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/image/layers"
	"github.com/dylanvgils/agentic-cli/internal/image/toolimage"
	"github.com/dylanvgils/agentic-cli/internal/image/versions"
	"github.com/dylanvgils/agentic-cli/internal/infra/platform"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_verifyAptPackages(t *testing.T) {
	client := newTestClient()

	t.Run("empty packages skips docker call", func(t *testing.T) {
		// Arrange
		called := false
		stubRunInteractiveFunc(t, client, func(_ ...string) error {
			called = true
			return nil
		})

		// Act
		err := client.verifyAptPackages(toolimage.BuildOptions{})

		// Assert
		require.NoError(t, err)
		assert.False(t, called, "expected no docker call for empty package list")
	})

	for _, tc := range []struct {
		name      string
		registry  string
		versions  map[string]string
		wantImage string
	}{
		{name: "pulls the debian image before checking packages", wantImage: "debian:" + versions.Defaults().Debian},
		{
			name:      "pulls the registry-prefixed image when a registry is set",
			registry:  "myregistry.example.com",
			wantImage: "myregistry.example.com/debian:" + versions.Defaults().Debian,
		},
		{
			name:      "pulls the pinned debian version",
			versions:  map[string]string{layers.BaseName: "12-slim"},
			wantImage: "debian:12-slim",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			get := stubRunInteractive(t, client)
			var checkArgs []string
			stubDockerRun(t, client, func(args ...string) (string, error) {
				checkArgs = args
				return "", nil
			})
			opts := toolimage.BuildOptions{
				AptPackages: []string{"make"},
				Registry:    tc.registry,
				Versions:    tc.versions,
			}

			// Act
			err := client.verifyAptPackages(opts)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, []string{"pull", tc.wantImage}, get()[:2])
			assert.Contains(t, checkArgs, tc.wantImage)
		})
	}

	t.Run("returns specific error for missing packages", func(t *testing.T) {
		// Arrange
		stubRunInteractive(t, client)
		stubDockerRunFixed(t, client, "badpkg\n", nil)
		packages := []string{
			"make",
			"badpkg",
		}

		// Act
		err := client.verifyAptPackages(toolimage.BuildOptions{AptPackages: packages})

		// Assert
		require.Error(t, err)
		assert.Contains(t, err.Error(), "apt packages not found")
		assert.Contains(t, err.Error(), "badpkg")
		assert.NotContains(t, err.Error(), "make")
	})

	t.Run("pull error returns error", func(t *testing.T) {
		// Arrange
		stubRunInteractiveFunc(t, client, func(_ ...string) error { return fmt.Errorf("pull failed") })

		// Act
		err := client.verifyAptPackages(toolimage.BuildOptions{AptPackages: []string{"make"}})

		// Assert
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to pull verification image")
	})
}

func Test_missingAptPackages(t *testing.T) {
	client := newTestClient()

	t.Run("checks the packages in the given image", func(t *testing.T) {
		// Arrange
		var capturedArgs []string
		stubDockerRun(t, client, func(args ...string) (string, error) {
			capturedArgs = args
			return "", nil
		})

		// Act
		missing, err := client.missingAptPackages([]string{"make", "gcc"}, "myregistry.example.com/debian:bookworm-slim")

		// Assert
		require.NoError(t, err)
		assert.Empty(t, missing)
		assert.Contains(t, capturedArgs, "myregistry.example.com/debian:bookworm-slim")
		assert.Contains(t, capturedArgs, "make")
		assert.Contains(t, capturedArgs, "gcc")
	})

	t.Run("returns missing package names from output", func(t *testing.T) {
		// Arrange
		stubDockerRunFixed(t, client, "curl\nbadpkg\n", nil)

		// Act
		missing, err := client.missingAptPackages([]string{"make", "curl", "badpkg"}, "debian:bookworm-slim")

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []string{"curl", "badpkg"}, missing)
	})

	t.Run("docker error returns error", func(t *testing.T) {
		// Arrange
		stubDockerRunFixed(t, client, "", fmt.Errorf("exit status 1"))

		// Act
		missing, err := client.missingAptPackages([]string{"make"}, "debian:bookworm-slim")

		// Assert
		require.Error(t, err)
		assert.Contains(t, err.Error(), "apt package verification failed")
		assert.Nil(t, missing)
	})
}

func Test_aptCheckArgs(t *testing.T) {
	// Arrange
	user := platform.HostUser()
	want := hardenedRunArgs(user)
	want = append(want,
		"--tmpfs=/tmp:mode=1777",
		"--tmpfs=/var/cache/apt:mode=1777",
		"--tmpfs=/var/lib/apt/lists:mode=1777",
		"debian:example",
		"sh",
		"-c",
		aptCheckScript,
		"--",
		"make",
		"gcc",
	)

	// Act
	args := aptCheckArgs([]string{"make", "gcc"}, "debian:example")

	// Assert
	assert.Equal(t, want, args)
}
