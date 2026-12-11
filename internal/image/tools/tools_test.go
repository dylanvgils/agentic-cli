package tools

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRegistry(t *testing.T) {
	// Act
	registry := Registry()

	// Assert - each tool under its own name
	for name := range Configs {
		got, ok := registry.Get(name)
		require.True(t, ok, name)
		assert.Equal(t, name, got.Name)
	}
}

func TestRegistry_names(t *testing.T) {
	// Arrange
	registry := Registry()

	// Act
	names := registry.Names()

	// Assert
	assert.Equal(t, []string{"claude", "copilot", "opencode", "pi"}, names)
}

func TestConfigs_stage(t *testing.T) {
	registry := Registry()
	for _, name := range registry.Names() {
		t.Run(name+" builds the tool stage as its own user", func(t *testing.T) {
			// Act
			stage := buildToolStage(name, "prev", Configs[name].Build, ImageInfo{})

			// Assert
			assert.Equal(t, "prev", stage.From.Image)
			assert.Equal(t, "tool", stage.From.As)
			result := renderStage(stage)
			assert.Contains(t, result, "useradd -l -u ${HOST_UID} -g ${HOST_GID} -m -s /bin/bash --non-unique "+name)
			assert.Contains(t, result, "TOOL_HOME=/home/"+name)
			assert.Contains(t, result, "agentic-version-"+name)
			assert.Contains(t, result, name+" --version")
		})
	}
}
