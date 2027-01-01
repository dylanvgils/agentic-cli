package selfupdate

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeCurl serves v1.5.0's files from $FIXTURES instead of GitHub.
const fakeCurl = `#!/bin/sh
while [ $# -gt 0 ]; do
  case "$1" in
  -o) out="$2"; shift ;;
  https://*) url="$1" ;;
  esac
  shift
done

case "$url" in
*/latest) echo '"tag_name": "v1.5.0"' ;;
*/checksums.txt) cp "$FIXTURES/checksums.txt" "$out" ;;
*) cp "$FIXTURES/archive" "$out" ;;
esac
`

func Test_installScript(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("install.sh is for Linux and macOS")
	}

	t.Run("replaces the binary instead of writing into it", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		target := writeInstalledBinary(t, home)
		running := filepath.Join(home, "running")
		require.NoError(t, os.Link(target, running))

		// Act
		out, err := runInstallScript(t, home, "sha256sum", "shasum")

		// Assert
		require.NoError(t, err, out)
		assertFileContent(t, target, "new binary")
		assertFileContent(t, running, "old binary")
		assert.NoFileExists(t, target+".new")
	})

	t.Run("refuses to install without a checksum tool", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		target := writeInstalledBinary(t, home)

		// Act
		out, err := runInstallScript(t, home)

		// Assert
		require.Error(t, err)
		assert.Contains(t, out, "Error: cannot verify checksum, neither sha256sum nor shasum found.")
		assertFileContent(t, target, "old binary")
	})
}

// writeInstalledBinary writes an installed binary under home and returns its path.
func writeInstalledBinary(t *testing.T, home string) string {
	t.Helper()

	dir := filepath.Join(home, ".local", "bin")
	require.NoError(t, os.MkdirAll(dir, 0o755))

	path := filepath.Join(dir, binaryName)
	require.NoError(t, os.WriteFile(path, []byte("old binary"), 0o755))
	return path
}

// runInstallScript runs install.sh with only its tools and checksumTools on PATH.
func runInstallScript(t *testing.T, home string, checksumTools ...string) (string, error) {
	t.Helper()

	archive := makeTarGz(t, []byte("new binary"))
	fixtures := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(fixtures, "archive"), archive, 0o644))
	checksums := []byte(validChecksums("v1.5.0", archive))
	require.NoError(t, os.WriteFile(filepath.Join(fixtures, checksumFile), checksums, 0o644))

	path := installScriptPath(t, checksumTools)
	cmd := exec.Command("bash", filepath.Join("..", "..", "..", "install.sh"))
	cmd.Env = []string{
		"HOME=" + home,
		"PATH=" + path,
		"FIXTURES=" + fixtures,
	}
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// installScriptPath returns a dir with the fake curl and links to install.sh's tools.
func installScriptPath(t *testing.T, checksumTools []string) string {
	t.Helper()

	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "curl"), []byte(fakeCurl), 0o755))

	tools := []string{
		"awk",
		"chmod",
		"cp",
		"grep",
		"gzip",
		"mkdir",
		"mktemp",
		"mv",
		"rm",
		"sed",
		"tar",
		"tr",
		"uname",
	}
	for _, tool := range tools {
		path, err := exec.LookPath(tool)
		require.NoError(t, err)
		require.NoError(t, os.Symlink(path, filepath.Join(dir, tool)))
	}

	// Only one of the checksum tools has to exist
	for _, tool := range checksumTools {
		if path, err := exec.LookPath(tool); err == nil {
			require.NoError(t, os.Symlink(path, filepath.Join(dir, tool)))
		}
	}
	return dir
}
