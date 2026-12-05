package cli

import (
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams/iostreamstest"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker/dockertest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_runPrune(t *testing.T) {
	t.Run("force clears the build cache without asking", func(t *testing.T) {
		// Arrange
		logBuf := iostreamstest.StubErr(t)
		cachePruned := false
		stubDocker(t, &dockertest.Fake{PruneBuildCacheFn: func() (string, error) {
			cachePruned = true
			return "", nil
		}})

		// Act
		err := runPrune(newTestPruneCmd(true, false), nil)

		// Assert
		require.NoError(t, err)
		assert.True(t, cachePruned)
		assert.Contains(t, logBuf.String(), "agentic: pruning unused resources")
		assert.NotContains(t, logBuf.String(), "[y/N]")
	})

	t.Run("without force a declined prompt keeps the build cache", func(t *testing.T) {
		// Arrange - empty stdin declines whether or not the test runs on a terminal
		iostreamstest.StubIn(t, "")
		iostreamstest.StubErr(t)
		cachePruned := false
		stubDocker(t, &dockertest.Fake{PruneBuildCacheFn: func() (string, error) {
			cachePruned = true
			return "", nil
		}})

		// Act
		err := runPrune(newTestPruneCmd(false, false), nil)

		// Assert
		require.NoError(t, err)
		assert.False(t, cachePruned)
	})

	t.Run("--logs removes every run's logs", func(t *testing.T) {
		// Arrange
		iostreamstest.StubErr(t)
		withTempToolHome(t)
		stubDocker(t, &dockertest.Fake{})
		log := writeProxyLog(t)

		// Act
		err := runPrune(newTestPruneCmd(true, true), nil)

		// Assert
		require.NoError(t, err)
		assert.NoFileExists(t, log)
	})
}
