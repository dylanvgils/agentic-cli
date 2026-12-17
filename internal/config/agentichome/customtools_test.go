package agentichome

import (
	"encoding/json"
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
	t.Run("keeps both definitions of one name", func(t *testing.T) {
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
		assert.ElementsMatch(t, []agenticrc.Tool{testTool("testtool"), changed}, loaded)
	})

	t.Run("a tool file with empty lists hashes like one without, also once stored", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		required := `[install]
url = "https://example.test/install.sh"
checksum = "` + strings.Repeat("a", 64) + `"
version_command = "testtool --version"
`
		empty := required + `args = []
after = []

[build]
bases = []
apt_packages = []
home_dirs = []
env = {}

[run]
allowed_hosts = []
credential_presets = []
state = []
`
		loaded := loadToolFile(t, empty)

		// Act
		err := SaveCustomTool(home, loaded)

		// Assert
		require.NoError(t, err)
		stored, err := LoadCustomTools(home)
		require.NoError(t, err)
		assert.Equal(t, []agenticrc.Tool{loaded}, stored)
		without := loadToolFile(t, required)
		assert.Equal(t, CustomToolHash(without), CustomToolHash(loaded))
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
		assert.ElementsMatch(t, []agenticrc.Tool{testTool("aider"), testTool("zed")}, loaded)
	})

	invalid := testTool("bad")
	invalid.Install.Checksum = ""
	invalidData, err := json.Marshal(invalid)
	require.NoError(t, err)
	otherHash := strings.Repeat("0", 64)

	for _, tc := range []struct {
		name    string
		hash    string
		content string
		wantErr string
	}{
		{
			name:    "corrupt file",
			hash:    otherHash,
			content: "{",
			wantErr: "parse <path>: unexpected end of JSON input",
		},
		{
			name:    "file whose content doesn't match its hash",
			hash:    otherHash,
			content: `{"name":"aider"}`,
			wantErr: "<path>: content doesn't match its name",
		},
		{
			name:    "invalid definition",
			hash:    CustomToolHash(invalid),
			content: string(invalidData),
			wantErr: `<path>: tool "bad": install.checksum must be the script's SHA-256 in lowercase hex`,
		},
	} {
		t.Run(tc.name+" is skipped and named", func(t *testing.T) {
			// Arrange
			home := t.TempDir()
			require.NoError(t, SaveCustomTool(home, testTool("aider")))
			path := customToolPath(home, tc.hash)
			require.NoError(t, os.WriteFile(path, []byte(tc.content), 0o600))
			wantErr := strings.ReplaceAll(tc.wantErr, "<path>", path)

			// Act
			loaded, err := LoadCustomTools(home)

			// Assert
			require.EqualError(t, err, wantErr)
			assert.Equal(t, []agenticrc.Tool{testTool("aider")}, loaded)
		})
	}
}

func TestRecordedTool(t *testing.T) {
	home := t.TempDir()
	tool := testTool("testtool")
	other := testTool("testtool")
	other.Install.VersionCommand = "testtool -v"
	tampered := testTool("testtool")
	tampered.Install.VersionCommand = "testtool --tampered"
	require.NoError(t, SaveCustomTool(home, tool))
	require.NoError(t, SaveCustomTool(home, other))
	tamperedHash := CustomToolHash(tampered)
	toolData, err := json.Marshal(tool)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(customToolPath(home, tamperedHash), toolData, 0o600))
	const wantErr = "no stored definition of testtool for this image: " +
		"run agentic build testtool in the project that defines it"

	t.Run("returns the definition stored under the hash, not another of that name", func(t *testing.T) {
		// Act
		recorded, err := RecordedTool(home, "testtool", CustomToolHash(tool))

		// Assert
		require.NoError(t, err)
		assert.Equal(t, tool, recorded)
	})

	for _, tc := range []struct {
		name string
		hash string
	}{
		{name: "no hash"},
		{name: "a hash that isn't stored", hash: strings.Repeat("0", 64)},
		{name: "content that doesn't match its hash", hash: tamperedHash},
		{name: "a path as hash", hash: "../agentic"},
	} {
		t.Run(tc.name+" is refused", func(t *testing.T) {
			// Act
			_, err := RecordedTool(home, "testtool", tc.hash)

			// Assert
			require.EqualError(t, err, wantErr)
		})
	}

	t.Run("another tool's definition is refused", func(t *testing.T) {
		// Act
		_, err := RecordedTool(home, "othertool", CustomToolHash(tool))

		// Assert
		require.ErrorContains(t, err, "no stored definition of othertool")
	})
}

func TestRemoveCustomTool(t *testing.T) {
	t.Run("deletes the stored tool", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		tool := testTool("testtool")
		hash := CustomToolHash(tool)
		require.NoError(t, SaveCustomTool(home, tool))

		// Act
		err := RemoveCustomTool(home, hash)

		// Assert
		require.NoError(t, err)
		assert.NoFileExists(t, customToolPath(home, hash))
	})

	for _, tc := range []struct {
		name string
		hash string
	}{
		{name: "missing file is a no-op", hash: strings.Repeat("a", 64)},
		{name: "malformed hash is a no-op", hash: "../agentic"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			err := RemoveCustomTool(t.TempDir(), tc.hash)

			// Assert
			require.NoError(t, err)
		})
	}
}

func Test_customToolHashes(t *testing.T) {
	t.Run("returns only files named by a hash, sorted", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		dir := filepath.Join(home, CustomToolsDirName)
		first := strings.Repeat("a", 64)
		second := strings.Repeat("b", 64)
		subdir := strings.Repeat("c", 64) + ".json"
		require.NoError(t, os.MkdirAll(filepath.Join(dir, subdir), 0o700))
		for _, file := range []string{second + ".json", first + ".json", first + ".txt", "aider.json"} {
			require.NoError(t, os.WriteFile(filepath.Join(dir, file), nil, 0o600))
		}

		// Act
		hashes, err := customToolHashes(home)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []string{first, second}, hashes)
	})

	t.Run("missing dir has no hashes", func(t *testing.T) {
		// Arrange
		home := t.TempDir()

		// Act
		hashes, err := customToolHashes(home)

		// Assert
		require.NoError(t, err)
		assert.Empty(t, hashes)
	})
}
