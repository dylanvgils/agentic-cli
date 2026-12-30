package agentichome

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSchema_matchesConfig(t *testing.T) {
	// Arrange
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "schemas", "agentic.schema.json"))
	require.NoError(t, err)
	var schema struct {
		ID         string         `json:"$id"`
		Properties map[string]any `json:"properties"`
	}
	require.NoError(t, json.Unmarshal(data, &schema))

	want := []string{"$schema"}
	config := reflect.TypeFor[Config]()
	for i := range config.NumField() {
		tag := config.Field(i).Tag.Get("json")
		name, _, _ := strings.Cut(tag, ",")
		want = append(want, name)
	}

	// Act
	keys := slices.Collect(maps.Keys(schema.Properties))

	// Assert
	assert.Equal(t, configSchemaURL, schema.ID)
	assert.ElementsMatch(t, want, keys, "every agentic.json key needs a property in agentic.schema.json")
}
