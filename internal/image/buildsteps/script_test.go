package buildsteps

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRenderScript(t *testing.T) {
	t.Run("fills in the vars without a trailing empty line", func(t *testing.T) {
		// Arrange
		vars := struct{ Names []string }{Names: []string{"test-a", "test-b"}}

		// Act
		lines := RenderScript("test", "echo {{join .Names \" \"}}\nexit 0\n", vars)

		// Assert
		assert.Equal(t, []string{"echo test-a test-b", "exit 0"}, lines)
	})

	t.Run("panics on a field the vars lack", func(t *testing.T) {
		// Act + Assert
		assert.Panics(t, func() { RenderScript("test", "{{.Missing}}", struct{}{}) })
	})
}

func TestScriptBlock(t *testing.T) {
	// Act
	block := ScriptBlock("test", "echo test\n", nil)

	// Assert
	assert.Equal(t, []string{"echo test"}, block.Lines)
}
