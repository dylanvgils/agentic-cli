package agentichome

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testTool returns a valid tool named name.
func testTool(name string) agenticrc.Tool {
	return agenticrc.Tool{
		Name: name,
		Install: agenticrc.ToolInstall{
			URL:            "https://example.test/install.sh",
			Checksum:       strings.Repeat("a", 64),
			VersionCommand: name + " --version",
		},
	}
}

func TestCustomToolHash(t *testing.T) {
	// Arrange
	tool := testTool("testtool")
	changed := testTool("testtool")
	changed.Install.VersionCommand = "testtool -v"

	// Act
	hash := CustomToolHash(tool)
	again := CustomToolHash(testTool("testtool"))
	changedHash := CustomToolHash(changed)

	// Assert
	assert.Len(t, hash, 64)
	assert.Equal(t, hash, again)
	assert.NotEqual(t, hash, changedHash)
}

func TestSaveCustomTool(t *testing.T) {
	t.Run("replaces an earlier definition", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		require.NoError(t, SaveCustomTool(home, testTool("testtool")))
		changed := testTool("testtool")
		changed.Install.VersionCommand = "testtool -v"

		// Act
		err := SaveCustomTool(home, changed)

		// Assert
		require.NoError(t, err)
		loaded, err := LoadCustomTools(home)
		require.NoError(t, err)
		assert.Equal(t, []agenticrc.Tool{changed}, loaded)
	})

	t.Run("invalid tool is not stored", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		invalid := testTool("../agentic")

		// Act
		err := SaveCustomTool(home, invalid)

		// Assert
		require.Error(t, err)
		assert.NoDirExists(t, filepath.Join(home, CustomToolsDirName))
	})
}

func TestRecordToolBuilt(t *testing.T) {
	defined := testTool("testtool")

	for _, tc := range []struct {
		name       string
		tool       string
		defined    *agenticrc.Tool
		wantStored []agenticrc.Tool
	}{
		{
			name:       "stores a project tool",
			tool:       "testtool",
			defined:    &defined,
			wantStored: []agenticrc.Tool{defined},
		},
		{name: "stores nothing for any other tool", tool: "claude"},
	} {
		t.Run(tc.name+" and resets its update check", func(t *testing.T) {
			// Arrange
			home := t.TempDir()

			// Act
			err := RecordToolBuilt(home, tc.tool, tc.defined)

			// Assert
			require.NoError(t, err)
			stored, err := LoadCustomTools(home)
			require.NoError(t, err)
			assert.Equal(t, tc.wantStored, stored)
			state, err := LoadState(home)
			require.NoError(t, err)
			assert.Contains(t, state.LastToolVersionCheck, tc.tool)
		})
	}
}

func TestLoadCustomTools(t *testing.T) {
	t.Run("returns the stored tools", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		require.NoError(t, SaveCustomTool(home, testTool("zed")))
		require.NoError(t, SaveCustomTool(home, testTool("aider")))

		// Act
		loaded, err := LoadCustomTools(home)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []agenticrc.Tool{testTool("aider"), testTool("zed")}, loaded)
	})

	for _, tc := range []struct {
		name    string
		file    string
		content string
		wantErr string
	}{
		{
			name:    "corrupt file",
			file:    "broken.json",
			content: "{",
			wantErr: "parse <dir>/broken.json: unexpected end of JSON input",
		},
		{
			name:    "file naming another tool",
			file:    "other.json",
			content: `{"name":"aider"}`,
			wantErr: `<dir>/other.json: defines tool "aider", not "other"`,
		},
		{
			name:    "invalid definition",
			file:    "bad.json",
			content: `{"name":"bad","install":{"url":"https://example.test/i.sh","version_command":"bad"}}`,
			wantErr: `<dir>/bad.json: tool "bad": install.checksum must be the script's SHA-256 in lowercase hex`,
		},
	} {
		t.Run(tc.name+" is skipped and named", func(t *testing.T) {
			// Arrange
			home := t.TempDir()
			require.NoError(t, SaveCustomTool(home, testTool("aider")))
			dir := filepath.Join(home, CustomToolsDirName)
			require.NoError(t, os.WriteFile(filepath.Join(dir, tc.file), []byte(tc.content), 0o600))
			wantErr := strings.ReplaceAll(tc.wantErr, "<dir>", dir)

			// Act
			loaded, err := LoadCustomTools(home)

			// Assert
			require.EqualError(t, err, wantErr)
			assert.Equal(t, []agenticrc.Tool{testTool("aider")}, loaded)
		})
	}
}

func TestCustomToolChanged(t *testing.T) {
	changed := testTool("testtool")
	changed.Install.VersionCommand = "testtool -v"

	for _, tc := range []struct {
		name   string
		stored []agenticrc.Tool
		want   bool
	}{
		{name: "the stored definition is unchanged", stored: []agenticrc.Tool{testTool("testtool")}},
		{name: "another stored definition is changed", stored: []agenticrc.Tool{changed}, want: true},
		{name: "no stored definition is changed", want: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			home := t.TempDir()
			for _, stored := range tc.stored {
				require.NoError(t, SaveCustomTool(home, stored))
			}

			// Act
			result := CustomToolChanged(home, testTool("testtool"))

			// Assert
			assert.Equal(t, tc.want, result)
		})
	}
}

func TestRemoveCustomTool(t *testing.T) {
	t.Run("deletes the stored tool", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		require.NoError(t, SaveCustomTool(home, testTool("testtool")))

		// Act
		err := RemoveCustomTool(home, "testtool")

		// Assert
		require.NoError(t, err)
		assert.NoFileExists(t, filepath.Join(home, CustomToolsDirName, "testtool.json"))
	})

	for _, tc := range []struct {
		name string
		tool string
	}{
		{name: "missing file is a no-op", tool: "testtool"},
		{name: "invalid name is a no-op", tool: "../agentic"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			err := RemoveCustomTool(t.TempDir(), tc.tool)

			// Assert
			require.NoError(t, err)
		})
	}
}

func Test_customToolNames(t *testing.T) {
	t.Run("returns only tool files, sorted", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		dir := filepath.Join(home, CustomToolsDirName)
		require.NoError(t, os.MkdirAll(filepath.Join(dir, "subdir.json"), 0o700))
		for _, file := range []string{"zed.json", "aider.json", "notes.txt"} {
			require.NoError(t, os.WriteFile(filepath.Join(dir, file), nil, 0o600))
		}

		// Act
		names, err := customToolNames(home)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []string{"aider", "zed"}, names)
	})

	t.Run("missing dir has no names", func(t *testing.T) {
		// Arrange
		home := t.TempDir()

		// Act
		names, err := customToolNames(home)

		// Assert
		require.NoError(t, err)
		assert.Empty(t, names)
	})
}
