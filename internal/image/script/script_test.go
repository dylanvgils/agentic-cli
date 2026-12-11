package script

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRender(t *testing.T) {
	t.Run("fills in the vars without a trailing empty line", func(t *testing.T) {
		// Arrange
		vars := struct{ Names []string }{Names: []string{"test-a", "test-b"}}

		// Act
		lines := Render("test", "echo {{join .Names \" \"}}\nexit 0\n", vars)

		// Assert
		assert.Equal(t, []string{"echo test-a test-b", "exit 0"}, lines)
	})

	t.Run("panics on a field the vars lack", func(t *testing.T) {
		// Act + Assert
		assert.Panics(t, func() { Render("test", "{{.Missing}}", struct{}{}) })
	})
}

func TestBlock(t *testing.T) {
	// Act
	block := Block("test", "echo test\n", nil)

	// Assert
	assert.Equal(t, []string{"echo test"}, block.Lines)
}
