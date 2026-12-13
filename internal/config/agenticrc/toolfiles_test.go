package agenticrc

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_loadToolFiles(t *testing.T) {
	t.Run("names each tool after its file, skipping hidden files", func(t *testing.T) {
		// Arrange
		dir := t.TempDir()
		writeToolFile(t, dir, "testtool")
		tools := writeToolFile(t, dir, "othertool")
		require.NoError(t, os.WriteFile(filepath.Join(tools, ".DS_Store"), []byte("x"), 0o644))

		// Act
		result, err := loadToolFiles(tools)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []string{"othertool", "testtool"}, toolNames(result))
		assert.Equal(t, "testtool --version", result[1].Install.VersionCommand)
	})

	for _, tc := range []struct {
		name    string
		file    string
		content string
		want    string
	}{
		{
			name:    "not a toml file",
			file:    "README.md",
			content: "x",
			want:    "not a tool file: name it <tool>.toml",
		},
		{
			name:    "invalid tool name",
			file:    "test-tool.toml",
			content: validToolFile,
			want:    `invalid tool name "test-tool": use a lowercase letter, then up to 31 lowercase letters or digits`,
		},
		{
			name:    "name key",
			file:    "testtool.toml",
			content: "name = \"other\"\n" + validToolFile,
			want:    "name is the file name: remove the name key",
		},
		{
			name:    "unknown key",
			file:    "testtool.toml",
			content: "unknown = 1\n" + validToolFile,
			want:    "unknown keys: [unknown]",
		},
		{
			name:    "invalid field",
			file:    "testtool.toml",
			content: "[install]\nurl = \"http://example.test\"\n",
			want:    `tool "testtool": install.url "http://example.test" must be an https URL without query or special characters` + "\ninstall.checksum must be the script's SHA-256 in lowercase hex\ninstall.version_command must not be empty",
		},
	} {
		t.Run(tc.name+" is refused", func(t *testing.T) {
			// Arrange
			dir := t.TempDir()
			path := filepath.Join(dir, tc.file)
			require.NoError(t, os.WriteFile(path, []byte(tc.content), 0o644))

			// Act
			_, err := loadToolFiles(dir)

			// Assert
			require.EqualError(t, err, path+": "+tc.want)
		})
	}

	t.Run("symlink out of the dir is refused", func(t *testing.T) {
		// Arrange
		outside := filepath.Join(t.TempDir(), "testtool.toml")
		require.NoError(t, os.WriteFile(outside, []byte(validToolFile), 0o644))
		dir := t.TempDir()
		require.NoError(t, os.Symlink(outside, filepath.Join(dir, "testtool.toml")))

		// Act
		_, err := loadToolFiles(dir)

		// Assert
		require.ErrorContains(t, err, "path escapes from parent")
	})
}
