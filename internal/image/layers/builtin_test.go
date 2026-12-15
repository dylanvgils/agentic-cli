package layers

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	df "github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
	"github.com/dylanvgils/agentic-cli/internal/image/versions"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuiltin(t *testing.T) {
	set := Builtin()

	t.Run("lists the base, then the extras by name", func(t *testing.T) {
		// Act
		names := set.Names()

		// Assert
		assert.Equal(t, []string{BaseName, "docker", "dotnet", "go", "java", "node"}, names)
	})

	for _, layer := range set.All() {
		t.Run(layer.Name+" has a title and its versions.json default", func(t *testing.T) {
			// Act
			want := versions.Layer(layer.Name)

			// Assert
			assert.NotEmpty(t, layer.Title)
			assert.NotEmpty(t, layer.Version)
			assert.Equal(t, want, layer.Version)
		})
	}

	for _, name := range set.Extras() {
		t.Run(name+" builds from the previous stage at the given version", func(t *testing.T) {
			// Arrange
			layer, _ := set.Get(name)
			versionArg := strings.ToUpper(name) + "_VERSION=test-version"

			// Act
			stage := layer.Stage("prev", "test-version")

			// Assert
			assert.Equal(t, df.From{Image: "prev", As: name}, stage.From)
			rendered := renderStage(stage)
			assert.Contains(t, rendered, versionArg)
			assert.Contains(t, rendered, "agentic-version-"+name)
		})
	}
}

func TestBuiltin_matchSchema(t *testing.T) {
	// Arrange
	set := Builtin()
	extras := set.Extras()

	// Act
	rc := readBuildSchema(t, "agenticrc.schema.json")
	tool := readBuildSchema(t, "agentic-tool.schema.json")

	// Assert
	versionKeys := slices.Collect(maps.Keys(rc.Versions.Properties))
	assert.ElementsMatch(t, extras, rc.Bases.Items.Enum, "build.bases enum in agenticrc.schema.json")
	assert.ElementsMatch(t, extras, versionKeys, "build.versions properties in agenticrc.schema.json")
	assert.ElementsMatch(t, extras, tool.Bases.Items.Enum, "build.bases enum in agentic-tool.schema.json")
}

// buildSchema is the part of a schema's build table that names the layers.
type buildSchema struct {
	Bases struct {
		Items struct {
			Enum []string `json:"enum"`
		} `json:"items"`
	} `json:"bases"`
	Versions struct {
		Properties map[string]any `json:"properties"`
	} `json:"versions"`
}

// readBuildSchema returns the build table of the schema in file.
func readBuildSchema(t *testing.T, file string) buildSchema {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "schemas", file))
	require.NoError(t, err)

	var schema struct {
		Properties struct {
			Build struct {
				Properties buildSchema `json:"properties"`
			} `json:"build"`
		} `json:"properties"`
	}
	require.NoError(t, json.Unmarshal(data, &schema))
	return schema.Properties.Build.Properties
}
