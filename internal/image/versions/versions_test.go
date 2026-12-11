package versions

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func Test_mustDecode(t *testing.T) {
	t.Run("decodes valid JSON", func(t *testing.T) {
		// Act
		got := mustDecode[Versions]([]byte(`{"node":"22"}`), "versions.json")

		// Assert
		assert.Equal(t, "22", got.Node)
	})

	t.Run("panics on malformed JSON", func(t *testing.T) {
		// Act + Assert
		assert.PanicsWithValue(t, "versions: parse embedded versions.json: unexpected end of JSON input", func() {
			mustDecode[Versions]([]byte(`{`), "versions.json")
		})
	})
}

func TestInstallChecksum(t *testing.T) {
	for _, tc := range []struct {
		name  string
		tool  string
		empty bool
	}{
		{name: "pinned tool returns its checksum", tool: "claude"},
		{name: "unknown tool returns empty", tool: "test-unknown", empty: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			result := InstallChecksum(tc.tool)

			// Assert
			assert.Equal(t, tc.empty, result == "")
		})
	}
}
