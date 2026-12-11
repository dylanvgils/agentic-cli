package tools

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRegistry(t *testing.T) {
	// Act
	registry := Registry()

	// Assert - no two configs share a name
	names := registry.Names()
	assert.Len(t, names, len(configs))
	assert.Equal(t, []string{"claude", "copilot", "opencode", "pi"}, names)
}

func TestConfigs_stage(t *testing.T) {
	for _, cfg := range configs {
		name := cfg.Name
		t.Run(name+" builds the tool stage as its own user", func(t *testing.T) {
			// Act
			stage := buildToolStage(name, "prev", cfg.Build, ImageInfo{})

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
