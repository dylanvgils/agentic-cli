package versions

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func Test_mustDecode(t *testing.T) {
	t.Run("decodes valid JSON", func(t *testing.T) {
		// Act
		got := mustDecode[Versions]([]byte(`{"go":"1.2.3"}`), "versions.json")

		// Assert
		assert.Equal(t, "1.2.3", got.Go)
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
		name   string
		tool   string
		wantOK bool
	}{
		{name: "pinned tool returns its checksum", tool: "claude", wantOK: true},
		{name: "unknown tool returns not ok", tool: "test-unknown"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			result, ok := InstallChecksum(tc.tool)

			// Assert
			assert.Equal(t, tc.wantOK, ok)
			assert.Equal(t, tc.wantOK, result != "")
		})
	}
}

func TestLayer(t *testing.T) {
	for _, tc := range []struct {
		name  string
		layer string
		empty bool
	}{
		{name: "pinned layer returns its version", layer: "node"},
		{name: "unknown layer returns empty", layer: "test-unknown", empty: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			result := Layer(tc.layer)

			// Assert
			assert.Equal(t, tc.empty, result == "")
		})
	}
}
