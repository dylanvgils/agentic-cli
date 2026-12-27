package cli

import (
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams/iostreamstest"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker/dockertest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_runPrune(t *testing.T) {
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
