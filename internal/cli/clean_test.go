package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams/iostreamstest"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker/dockertest"
	"github.com/dylanvgils/agentic-cli/internal/runtime/microsandbox/microsandboxtest"
	"github.com/dylanvgils/agentic-cli/internal/usecase/clean"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_runClean(t *testing.T) {
	// Keep the repo's own .agenticrc.toml out of the test
	t.Chdir(t.TempDir())
	// Keep a host msb's images out of the test
	stubMicrosandbox(t, &microsandboxtest.Fake{})

	t.Run("cleans images and global resources with all and no tool", func(t *testing.T) {
		// Arrange - confirms runClean wires clean.Resolve -> clean.Apply, shared resources included
		// together for a bare --all; output formatting and per-target cleanup mechanics
		// are covered by internal/usecase/clean's own tests.
		t.Chdir(t.TempDir())
		logBuf := iostreamstest.StubErr(t)
		var cleaned []string
		basesCleaned := false
		stubDocker(t, &dockertest.Fake{
			ListAllImagesFn: func(...docker.ImageFilter) ([]*docker.ImageInfo, error) {
				return []*docker.ImageInfo{{Image: "agentic-claude", Namespace: "agentic", Tool: "claude"}}, nil
			},
			CleanImageFn: func(image string) error {
				cleaned = append(cleaned, image)
				return nil
			},
			CleanBaseImagesFn: func() error {
				basesCleaned = true
				return nil
			},
		})
		var msbCleaned []string
		stubMicrosandbox(t, &microsandboxtest.Fake{
			CleanImageFn: func(image string) error {
				msbCleaned = append(msbCleaned, image)
				return nil
			},
		})
		cmd := newTestCleanCmd()
		require.NoError(t, cmd.Flags().Set(allFlagName, "true"))

		// Act
		err := runClean(cmd, []string{})

		// Assert
		require.NoError(t, err)
		assert.Contains(t, cleaned, "agentic-claude")
		assert.Contains(t, msbCleaned, "agentic-claude")
		assert.True(t, basesCleaned)
		assert.Contains(t, logBuf.String(), "agentic: removing 1 image(s): ")
		assert.Contains(t, logBuf.String(), "\n\nagentic: removing shared resources", "a blank line sets the shared resources apart")
	})

	t.Run("skips microsandbox when msb isn't installed", func(t *testing.T) {
		// Arrange
		stubDocker(t, &dockertest.Fake{})
		msbCleaned := false
		stubMicrosandbox(t, &microsandboxtest.Fake{
			AvailableFn: func() error { return errors.New("msb not found") },
			CleanImageFn: func(string) error {
				msbCleaned = true
				return nil
			},
		})

		// Act
		err := runClean(newTestCleanCmd(), []string{"claude"})

		// Assert
		require.NoError(t, err)
		assert.False(t, msbCleaned)
	})

	t.Run("removes the tool's data with --data and --force", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		stubToolHome(t, home)
		dataDir := filepath.Join(home, tools.ToolsDirName, "claude", "data")
		require.NoError(t, os.MkdirAll(dataDir, 0o700))
		stubDocker(t, &dockertest.Fake{})
		cmd := newTestCleanCmd()
		require.NoError(t, cmd.Flags().Set(dataFlagName, "true"))
		require.NoError(t, cmd.Flags().Set("force", "true"))

		// Act
		err := runClean(cmd, []string{"claude"})

		// Assert
		require.NoError(t, err)
		assert.NoDirExists(t, dataDir)
	})

	t.Run("removes nothing when the data removal isn't confirmed", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		stubToolHome(t, home)
		dataDir := filepath.Join(home, tools.ToolsDirName, "claude", "data")
		require.NoError(t, os.MkdirAll(dataDir, 0o700))
		imageCleaned := false
		stubDocker(t, &dockertest.Fake{CleanImageFn: func(string) error {
			imageCleaned = true
			return nil
		}})
		cmd := newTestCleanCmd()
		require.NoError(t, cmd.Flags().Set(dataFlagName, "true"))

		// Act
		err := runClean(cmd, []string{"claude"})

		// Assert
		require.NoError(t, err)
		assert.DirExists(t, dataDir)
		assert.False(t, imageCleaned)
	})

	t.Run("propagates error from cleanTargets", func(t *testing.T) {
		// Arrange
		stubDocker(t, &dockertest.Fake{
			CleanImageFn: func(image string) error { return fmt.Errorf("fail on %s", image) },
		})

		// Act
		err := runClean(newTestCleanCmd(), []string{"claude"})

		// Assert
		assert.ErrorContains(t, err, "fail on agentic-claude")
	})
}

func Test_logCleanSummary(t *testing.T) {
	// Act
	out := iostreamstest.CaptureErr(t, func() { logCleanSummary(clean.Plan{}) })

	// Assert
	assert.Empty(t, out)
}

func Test_cleanToolNamesFunc(t *testing.T) {
	// Arrange
	t.Chdir(t.TempDir())
	home := t.TempDir()
	stubToolHome(t, home)
	require.NoError(t, os.MkdirAll(filepath.Join(home, tools.ToolsDirName, "removed"), 0o700))
	stubDocker(t, &dockertest.Fake{})
	stubMicrosandbox(t, &microsandboxtest.Fake{})
	cmd := newTestCleanCmd()
	require.NoError(t, cmd.Flags().Set(dataFlagName, "true"))

	// Act
	names, _ := cleanToolNamesFunc(cmd, nil, "")

	// Assert
	assert.Contains(t, names, "removed", "--data also completes tools that only have data")
}
