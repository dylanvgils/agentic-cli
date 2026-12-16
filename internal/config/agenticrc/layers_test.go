package agenticrc

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_findLayers(t *testing.T) {
	t.Run("no files", func(t *testing.T) {
		// Act
		layers, err := findLayers(t.TempDir())

		// Assert
		require.NoError(t, err)
		assert.Empty(t, layers)
	})

	t.Run("parses each layer outermost first", func(t *testing.T) {
		// Arrange
		dirs := nestedDirs(t, 1)
		parentRC := writeRCIn(t, dirs[0], "[run]\ncpus = \"2\"\n")
		childRC := writeRCIn(t, dirs[1], "[run]\ncpus = \"8\"\n")

		// Act
		layers, err := findLayers(dirs[1])

		// Assert
		require.NoError(t, err)
		require.Len(t, layers, 2)
		assert.Equal(t, parentRC, layers[0].Path)
		assert.Equal(t, "2", layers[0].Config.Run.CPUs)
		assert.Equal(t, childRC, layers[1].Path)
		assert.Equal(t, "8", layers[1].Config.Run.CPUs)
	})

	t.Run("stops at root", func(t *testing.T) {
		// Arrange
		dirs := nestedDirs(t, 2)
		writeRCIn(t, dirs[0], "[run]\ncpus = \"1\"\n")
		parentRC := writeRCIn(t, dirs[1], "root = true\n[run]\ncpus = \"2\"\n")
		childRC := writeRCIn(t, dirs[2], "[run]\ncpus = \"8\"\n")

		// Act
		layers, err := findLayers(dirs[2])

		// Assert - grandparent excluded because parent has root=true
		require.NoError(t, err)
		require.Len(t, layers, 2)
		assert.Equal(t, parentRC, layers[0].Path)
		assert.Equal(t, childRC, layers[1].Path)
	})

	t.Run("adds a level's tool files to its layer", func(t *testing.T) {
		// Arrange
		dirs := nestedDirs(t, 1)
		toolsDir := writeToolFile(t, dirs[0], "testtool")
		childRC := writeRCIn(t, dirs[1], "[run]\ncpus = \"8\"\n")
		writeToolFile(t, dirs[1], "othertool")

		// Act
		layers, err := findLayers(dirs[1])

		// Assert
		require.NoError(t, err)
		require.Len(t, layers, 2)
		assert.Equal(t, toolsDir, layers[0].Path)
		assert.Equal(t, []string{"testtool"}, toolNames(layers[0].Config.Tools))
		assert.Equal(t, childRC, layers[1].Path)
		assert.Equal(t, []string{"othertool"}, toolNames(layers[1].Config.Tools))
	})

	t.Run("skips a tools dir without tool files", func(t *testing.T) {
		// Arrange
		dirs := nestedDirs(t, 1)
		stateDir := filepath.Join(dirs[0], ".agentic", "tools", "claude", "data")
		require.NoError(t, os.MkdirAll(stateDir, 0o755))

		// Act
		layers, err := findLayers(dirs[1])

		// Assert
		require.NoError(t, err)
		assert.Empty(t, layers)
	})

	t.Run("returns error on invalid file", func(t *testing.T) {
		// Arrange
		dir := t.TempDir()
		rcPath := writeRCIn(t, dir, "not valid toml [[[")

		// Act
		layers, err := findLayers(dir)

		// Assert
		require.ErrorContains(t, err, rcPath)
		assert.Empty(t, layers)
	})
}

func Test_collectLevels(t *testing.T) {
	for _, tc := range []struct {
		name        string
		parentRC    bool
		childRC     bool
		childTools  bool
		parentTools bool
	}{
		{name: "no file"},
		{name: "rc in start dir", childRC: true},
		{name: "rc in parent dir", parentRC: true},
		{name: "tools dir only", childTools: true},
		{name: "rc and tools dir in one dir", childRC: true, childTools: true},
		{name: "innermost first across levels", parentTools: true, childRC: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			dirs := nestedDirs(t, 1)
			child := level{}
			parent := level{}
			if tc.childRC {
				child.rc = writeRCIn(t, dirs[1], "")
			}
			if tc.childTools {
				child.tools = writeToolFile(t, dirs[1], "testtool")
			}
			if tc.parentRC {
				parent.rc = writeRCIn(t, dirs[0], "")
			}
			if tc.parentTools {
				parent.tools = writeToolFile(t, dirs[0], "testtool")
			}
			var want []level
			for _, lvl := range []level{child, parent} {
				if lvl != (level{}) {
					want = append(want, lvl)
				}
			}

			// Act
			levels := collectLevels(dirs[1])

			// Assert
			assert.Equal(t, want, levels)
		})
	}
}
