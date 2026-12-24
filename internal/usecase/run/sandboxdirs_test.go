package run

import (
	"os"
	"path/filepath"
	"strings"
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
			name:    "mount replaces a symlinked dir",
			entries: []string{"link/node_modules"},
			taken:   []sandbox.Mount{{Source: "mine", Target: "/workspace/link/node_modules", Named: true}},
		},
		{
			name:    "workspace mount is no overlap",
			entries: []string{"node_modules"},
			taken:   []sandbox.Mount{{Source: ws.dir, Target: "/workspace"}},
			want:    []string{"/workspace/node_modules"},
		},
		{
			name:    "named dir goes before a glob inside it",
			entries: []string{"packages/*/lib", "packages"},
			want:    []string{"/workspace/packages"},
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
		taken []sandbox.Mount
		want  string
	}{
		{
			name:  "file",
			entry: "package.json",
			want:  `sandbox_dirs "package.json": package.json is not a directory`,
		},
		{
			name:  "dir inside another mount",
			entry: "packages/a/node_modules",
			taken: []sandbox.Mount{{Source: "mine", Target: "/workspace/packages", Named: true}},
			want:  `sandbox_dirs "packages/a/node_modules": packages/a/node_modules overlaps the mount at /workspace/packages`,
		},
		{
			name:  "dir around another mount",
			entry: "node_modules",
			taken: []sandbox.Mount{{Source: "vite", Target: "/workspace/node_modules/.vite", Named: true}},
			want:  `sandbox_dirs "node_modules": node_modules overlaps the mount at /workspace/node_modules/.vite`,
		},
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
		{
			name:  "path that would add a line to the instructions",
			entry: "a\nb",
			want:  `sandbox_dirs "a\nb": "a\nb": a path can't contain unprintable characters`,
		},
	} {
		t.Run(tc.name+" is refused", func(t *testing.T) {
			// Act
			_, err := sandboxDirMounts([]string{tc.entry}, tc.taken)

			// Assert
			assert.EqualError(t, err, tc.want)
		})
	}
}

func Test_matchSandboxDirs(t *testing.T) {
	ws := chdirSymlinkWorkspace(t)
	writePackageJSON(t, ws.real)
	require.NoError(t, os.MkdirAll(filepath.Join(ws.dir, "other"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(ws.dir, "other", "build"), nil, 0o600))

	for _, tc := range []struct {
		name  string
		entry string
		used  []sandbox.Mount
		want  string // the one target left
		warn  string
	}{
		{
			name:  "symlink",
			entry: "*/node_modules",
			want:  "/workspace/real/node_modules",
			warn:  "link/node_modules goes through workspace symlink",
		},
		{
			name:  "file",
			entry: "[or]*/build",
			want:  "/workspace/real/build",
			warn:  "other/build is not a directory",
		},
		{
			name:  "dir inside another mount",
			entry: "[or]*/cache",
			used:  []sandbox.Mount{{Source: "mine", Target: "/workspace/other", Named: true}},
			want:  "/workspace/real/cache",
			warn:  "other/cache overlaps the mount at /workspace/other",
		},
	} {
		t.Run("glob skips a "+tc.name+" with a warning", func(t *testing.T) {
			// Arrange
			stderr := iostreamstest.StubErr(t)

			// Act
			mounts, err := matchSandboxDirs(tc.entry, ws.dir, tc.used)

			// Assert
			require.NoError(t, err)
			require.Len(t, mounts, 1)
			assert.Equal(t, tc.want, mounts[0].Target)
			assert.Contains(t, stderr.String(), tc.warn)
		})
	}
}

func Test_findSandboxDirs(t *testing.T) {
	dir := t.TempDir()
	for _, pkg := range []string{"apps/web", "node_modules/dep", ".hidden/pkg"} {
		writePackageJSON(t, filepath.Join(dir, pkg))
	}

	for _, tc := range []struct {
		name  string
		entry string
		want  []string
	}{
		{
			name:  "glob skips hidden dirs and installed packages",
			entry: "*/*/node_modules",
			want:  []string{"apps/web/node_modules"},
		},
		{
			name:  "glob skips them for other dirs too",
			entry: "*/dist",
			want:  []string{"apps/dist"},
		},
		{
			name:  "glob starting with a dot matches hidden dirs",
			entry: ".*/pkg/node_modules",
			want:  []string{".hidden/pkg/node_modules"},
		},
		{
			name:  "node_modules named in the entry is matched",
			entry: "node_modules/*/dist",
			want:  []string{"node_modules/dep/dist"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			dirs, err := findSandboxDirs(tc.entry, dir)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tc.want, dirs)
		})
	}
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
		assert.Regexp(t, `^my-app-packages-a-node_modules-[0-9a-f]{32}$`, name)
		assert.Equal(t, name, again)
	})

	t.Run("drops a leading underscore, which docker refuses", func(t *testing.T) {
		// Act
		name := sandboxVolumeName("/example.test/_app", "node_modules")

		// Assert
		assert.Regexp(t, `^app-node_modules-`, name)
	})

	t.Run("is only the hash without any valid character", func(t *testing.T) {
		// Act
		name := sandboxVolumeName("/example.test/проект", "кэш")

		// Assert
		assert.Regexp(t, `^[0-9a-f]{32}$`, name)
	})

	t.Run("caps a long path, still differing per dir", func(t *testing.T) {
		// Arrange
		long := strings.Repeat("a", 300)

		// Act
		one := sandboxVolumeName("/example.test/app", long+"/one")
		other := sandboxVolumeName("/example.test/app", long+"/other")

		// Assert
		assert.Len(t, one, maxVolumeLabel+33) // a dash and the hash
		assert.NotEqual(t, one, other)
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
