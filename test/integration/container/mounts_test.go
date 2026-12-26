//go:build integration

package container

import (
	"crypto/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dylanvgils/agentic-cli/test/integration/platform"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestToolMounts checks the tool container only gets the mounts it should, writable only where it should be.
func TestToolMounts(t *testing.T) {
	t.Run("no docker socket", func(t *testing.T) {
		// Act
		out := platform.NewToolRun(t).Run("for s in /var/run/docker.sock /run/docker.sock; do test -e $s && echo socket=$s; done; echo checked")

		// Assert
		assert.Contains(t, out, "checked")
		assert.NotContains(t, out, "socket=")
	})

	t.Run("read-only sub-path mount blocks writes inside writable workspace", func(t *testing.T) {
		// Arrange
		lockedDir := platform.TempDirIn(t, platform.WorkDir())
		locked := "/workspace/" + filepath.Base(lockedDir)
		script := writableScript("workspace", locked+"-ctl") + "; " + writableScript("locked", locked+"/x")

		// Act
		out := platform.NewToolRun(t).
			WithVolume(lockedDir + ":" + locked).
			Run(script)

		// Assert
		assert.Contains(t, out, "workspace=rw")
		assert.Contains(t, out, "locked=ro")
	})

	t.Run("extra bind mount is read-only unless rw", func(t *testing.T) {
		// Arrange
		defaultDir := platform.TempDirIn(t, platform.RootDir())
		rwDir := platform.TempDirIn(t, platform.RootDir())
		script := writableScript("default", "/mnt/default/x") + "; " + writableScript("opted", "/mnt/rw/x")

		// Act
		out := platform.NewToolRun(t).
			WithVolume(defaultDir + ":/mnt/default").
			WithVolume(rwDir + ":/mnt/rw:rw").
			Run(script)

		// Assert
		assert.Contains(t, out, "default=ro")
		assert.Contains(t, out, "opted=rw")
	})

	t.Run("mount through a workspace symlink is refused", func(t *testing.T) {
		// Arrange
		link := filepath.Join(platform.WorkDir(), ".git")
		require.NoError(t, os.Symlink(platform.TempDirIn(t, platform.RootDir()), link))
		t.Cleanup(func() { _ = os.Remove(link) })

		// Act
		out := platform.NewToolRun(t).
			WithVolume("./.git:/mnt/git").
			RunFailing("echo started")

		// Assert
		assert.Contains(t, out, "goes through workspace symlink")
		assert.NotContains(t, out, "started")
	})
}

// TestSandboxDirs checks a sandbox dir hides the host's copy and keeps the sandbox's own across runs.
func TestSandboxDirs(t *testing.T) {
	// Arrange
	run := platform.NewToolRun(t).WithSandboxDirs("node_modules", "packages/*/node_modules")
	dir := run.Dir()
	removeVolumesOf(t, dir)
	hostModules := filepath.Join(dir, "node_modules")
	nested := filepath.Join(dir, "packages", "a")
	require.NoError(t, os.MkdirAll(nested, 0o755))
	require.NoError(t, os.Mkdir(hostModules, 0o755))
	for _, file := range []string{
		filepath.Join(dir, "package.json"),
		filepath.Join(nested, "package.json"),
		filepath.Join(hostModules, "host-marker"),
	} {
		require.NoError(t, os.WriteFile(file, []byte("{}"), 0o644))
	}

	// Act
	first := run.Run("ls node_modules; touch node_modules/marker packages/a/node_modules/marker && echo written")
	second := run.Run("ls node_modules/marker packages/a/node_modules/marker")

	// Assert
	assert.Contains(t, first, "written")
	assert.NotContains(t, first, "host-marker")
	assert.Contains(t, second, "packages/a/node_modules/marker")
	assert.FileExists(t, filepath.Join(hostModules, "host-marker"))
	assert.NoFileExists(t, filepath.Join(hostModules, "marker"))
	assert.NoFileExists(t, filepath.Join(nested, "node_modules", "marker"))
}

// TestVolumeCreateIsWritable checks the tool can write to a volume from agentic volume create.
func TestVolumeCreateIsWritable(t *testing.T) {
	// Arrange
	name := "agentic-itest-" + strings.ToLower(rand.Text())
	t.Cleanup(func() {
		platform.Docker(
			t,
			"volume",
			"rm",
			"--force",
			name,
		)
	})
	create := platform.AgenticCmd("volume", "create", name)
	out, err := create.CombinedOutput()
	require.NoError(t, err, string(out))
	run := platform.NewToolRun(t).
		WithVolume(name + ":$CONTAINER_HOME/.itest-cache")
	script := writableScript("volume", "$HOME/.itest-cache/file")

	// Act
	got := run.Run(script)

	// Assert
	assert.Contains(t, got, "volume=rw")
}
