package logging

import (
	"errors"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams/iostreamstest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFailures(t *testing.T) {
	t.Run("several targets warn per failure and are named in the error", func(t *testing.T) {
		// Arrange
		logs := iostreamstest.StubErr(t)
		failures := NewFailures("build", 3)
		failures.Fail("agentic-claude", errors.New("no space"))
		failures.Fail("agentic-pi", errors.New("timeout"))

		// Act
		err := failures.Err()

		// Assert
		require.EqualError(t, err, "build failed for agentic-claude, agentic-pi")
		assert.Equal(t, "agentic: warning: agentic-claude: no space\nagentic: warning: agentic-pi: timeout\n", logs.String())
	})

	t.Run("a lone target returns its own error without a warning", func(t *testing.T) {
		// Arrange
		logs := iostreamstest.StubErr(t)
		failures := NewFailures("build", 1)
		failures.Fail("agentic-claude", errors.New("no space"))

		// Act
		err := failures.Err()

		// Assert
		require.EqualError(t, err, "no space")
		assert.Empty(t, logs.String())
	})

	t.Run("no failure returns nil", func(t *testing.T) {
		// Arrange
		failures := NewFailures("build", 2)

		// Act
		err := failures.Err()

		// Assert
		assert.NoError(t, err)
	})
}
