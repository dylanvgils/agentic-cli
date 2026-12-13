package version

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestParse(t *testing.T) {
	// Act
	result := Parse("claude v3.7.0")

	// Assert
	assert.Equal(t, "3.7.0", result)
}
