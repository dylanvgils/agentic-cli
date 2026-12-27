package batch

import (
	"errors"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams/iostreamstest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBatch(t *testing.T) {
	t.Run("several targets warn per failure and are named in the error", func(t *testing.T) {
		// Arrange
		logs := iostreamstest.StubErr(t)
		b := New("build", 3)
		b.Fail("agentic-claude", errors.New("no space"))
		b.Fail("agentic-pi", errors.New("timeout"))

		// Act
		err := b.Err()

		// Assert
		require.EqualError(t, err, "build failed for agentic-claude, agentic-pi")
		assert.Equal(t, "agentic: warning: agentic-claude: no space\nagentic: warning: agentic-pi: timeout\n", logs.String())
	})

	t.Run("a lone target returns its own error without a warning", func(t *testing.T) {
		// Arrange
		logs := iostreamstest.StubErr(t)
		b := New("build", 1)
		b.Fail("agentic-claude", errors.New("no space"))

		// Act
		err := b.Err()

		// Assert
		require.EqualError(t, err, "no space")
		assert.Empty(t, logs.String())
	})

	t.Run("no failure returns nil", func(t *testing.T) {
		// Arrange
		b := New("build", 2)

		// Act
		err := b.Err()

		// Assert
		assert.NoError(t, err)
	})
}
