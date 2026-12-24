package run

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams/iostreamstest"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_sandboxDirMounts(t *testing.T) {
	ws := chdirSymlinkWorkspace(t)
	for _, dir := range []string{".", "packages/a", "packages/b", "real"} {
		writePackageJSON(t, filepath.Join(ws.dir, dir))
	}
	require.NoError(t, os.MkdirAll(filepath.Join(ws.dir, "packages", "docs"), 0o700))
	require.NoError(t, os.MkdirAll(filepath.Join(ws.dir, "a:b"), 0o700))

	for _, tc := range []struct {
		name    string
		entries []string
		taken   []sandbox.Mount
		want    []string // targets
	}{
		{
			name: "no entries",
		},
		{
			name:    "missing dir next to a package.json",
			entries: []string{"node_modules"},
			want:    []string{"/workspace/node_modules"},
		},
		{
			name:    "glob takes only the packages",
			entries: []string{"packages/*/node_modules"},
			want:    []string{"/workspace/packages/a/node_modules", "/workspace/packages/b/node_modules"},
		},
		{
			name:    "node_modules without a package.json is skipped",
			entries: []string{"packages/docs/node_modules"},
		},
		{
			name:    "other dir needs no package.json",
			entries: []string{"packages/docs/.venv"},
			want:    []string{"/workspace/packages/docs/.venv"},
		},
		{
			name:    "missing parent is skipped",
			entries: []string{"missing/.venv"},
		},
		{
			name:    "same dir twice is mounted once",
			entries: []string{"node_modules", "./node_modules/"},
			want:    []string{"/workspace/node_modules"},
		},
		{
			name:    "target with a mount already is skipped",
			entries: []string{"node_modules"},
			taken:   []sandbox.Mount{{Source: "mine", Target: "/workspace/node_modules/", Named: true}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			mounts, err := sandboxDirMounts(tc.entries, tc.taken)

			// Assert
			require.NoError(t, err)
			var targets []string
			for _, m := range mounts {
				assert.True(t, m.Named)
				targets = append(targets, m.Target)
			}
			assert.Equal(t, tc.want, targets)
		})
	}

	for _, tc := range []struct {
		name  string
		entry string
		want  string
	}{
		{
			name:  "path through a workspace symlink",
			entry: "link/node_modules",
			want:  `sandbox_dirs "link/node_modules": link/node_modules goes through workspace symlink ` + filepath.Join(ws.dir, "link"),
		},
		{
			name:  "path that would change the volume spec",
			entry: "a:b/x",
			want:  `sandbox_dirs "a:b/x": a:b/x: a path can't contain a colon`,
		},
	} {
		t.Run(tc.name+" is refused", func(t *testing.T) {
			// Act
			_, err := sandboxDirMounts([]string{tc.entry}, nil)

			// Assert
			assert.EqualError(t, err, tc.want)
		})
	}
}

// Test_matchSandboxDirs checks a glob skips a symlinked match with a warning.
func Test_matchSandboxDirs(t *testing.T) {
	// Arrange
	ws := chdirSymlinkWorkspace(t)
	writePackageJSON(t, ws.real)
	stderr := iostreamstest.StubErr(t)

	// Act
	dirs, err := matchSandboxDirs("*/node_modules", ws.dir)

	// Assert
	require.NoError(t, err)
	assert.Equal(t, []string{"real/node_modules"}, dirs)
	assert.Contains(t, stderr.String(), "link/node_modules goes through workspace symlink")
}

func Test_createMountpoints(t *testing.T) {
	mounts := []sandbox.Mount{{Source: "example", Target: "/workspace/a/node_modules", Named: true}}

	t.Run("creates missing dirs", func(t *testing.T) {
		// Arrange
		dir := t.TempDir()
		t.Chdir(dir)

		// Act
		err := createMountpoints(mounts)

		// Assert
		require.NoError(t, err)
		assert.DirExists(t, filepath.Join(dir, "a", "node_modules"))
	})

	t.Run("refuses a link leading outside the workspace", func(t *testing.T) {
		// Arrange
		ws := chdirSymlinkWorkspace(t)
		planted := []sandbox.Mount{{Source: "example", Target: "/workspace/escape/x", Named: true}}

		// Act
		err := createMountpoints(planted)

		// Assert
		require.Error(t, err)
		assert.NoDirExists(t, filepath.Join(ws.outside, "x"))
	})
}

func Test_sandboxVolumeName(t *testing.T) {
	t.Run("is readable, valid and stable", func(t *testing.T) {
		// Act
		name := sandboxVolumeName("/example.test/.my app", "packages/a/node_modules")
		again := sandboxVolumeName("/example.test/.my app", "packages/a/node_modules")

		// Assert
		assert.Regexp(t, `^my-app-packages-a-node_modules-[0-9a-f]{8}$`, name)
		assert.Equal(t, name, again)
	})

	t.Run("differs per project and dir", func(t *testing.T) {
		// Act
		one := sandboxVolumeName("/example.test/one/app", "a/b")
		otherProject := sandboxVolumeName("/example.test/two/app", "a/b")
		otherDir := sandboxVolumeName("/example.test/one/app", "a-b")

		// Assert
		assert.NotEqual(t, one, otherProject)
		assert.NotEqual(t, one, otherDir)
	})
}
