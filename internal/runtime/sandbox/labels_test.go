package sandbox

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestLabelEntry(t *testing.T) {
	// Act
	entry := LabelEntry("agentic.run", "test-run")

	// Assert
	assert.Equal(t, "agentic.run=test-run", entry)
}
