//go:build integration

package microsandbox

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/dylanvgils/agentic-cli/test/integration/platform"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestMicrosandboxRun checks a tool runs in its own VM with the run's mounts, limits and allowlist; the subtests run in
// parallel, as MicrosandboxMain already loaded the image.
func TestMicrosandboxRun(t *testing.T) {
	t.Run("runs in its own kernel", func(t *testing.T) {
		t.Parallel()

		// Arrange
		host, err := exec.Command("uname", "-r").Output()
		require.NoError(t, err)

		// Act
		out := platform.NewToolRun(t).
			InMicrosandbox().
			Run("echo kernel=$(uname -r)")

		// Assert
		assert.Contains(t, out, "kernel=")
		assert.NotContains(t, out, "kernel="+strings.TrimSpace(string(host)))
	})

	t.Run("reuses the loaded image", func(t *testing.T) {
		t.Parallel()

		// Act
		out := platform.NewToolRun(t).
			InMicrosandbox().
			Run("true")

		// Assert
		assert.NotContains(t, out, "into microsandbox")
	})

	t.Run("workspace is writable", func(t *testing.T) {
		t.Parallel()

		// Arrange
		name := filepath.Base(platform.TempDirIn(t, platform.WorkDir()))

		// Act
		platform.NewToolRun(t).
			InMicrosandbox().
			Run("echo written > /workspace/" + name + "/out")

		// Assert
		got, err := os.ReadFile(filepath.Join(platform.WorkDir(), name, "out"))
		require.NoError(t, err)
		assert.Equal(t, "written\n", string(got))
	})

	t.Run("files look the same on the host", func(t *testing.T) {
		t.Parallel()

		// Arrange
		dir := platform.TempDirIn(t, platform.WorkDir())
		require.NoError(t, os.WriteFile(filepath.Join(dir, "host"), nil, 0o644))
		script := hostFilesScript("/workspace/" + filepath.Base(dir))

		// Act
		out := platform.NewToolRun(t).
			InMicrosandbox().
			Run(script)

		// Assert
		assert.Contains(t, out, "owner=same")

		plain, err := os.Lstat(filepath.Join(dir, "plain"))
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o644), plain.Mode())

		executable, err := os.Lstat(filepath.Join(dir, "executable"))
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o755), executable.Mode())

		target, err := os.Readlink(filepath.Join(dir, "link"))
		require.NoError(t, err)
		assert.Equal(t, "plain", target)
	})

	t.Run("extra bind mount is read-only unless rw", func(t *testing.T) {
		t.Parallel()

		// Arrange
		defaultDir := platform.TempDirIn(t, platform.RootDir())
		rwDir := platform.TempDirIn(t, platform.RootDir())
		script := writableScript("default", "/mnt/default/x") + "; " + writableScript("opted", "/mnt/rw/x")

		// Act
		out := platform.NewToolRun(t).
			InMicrosandbox().
			WithVolume(defaultDir + ":/mnt/default").
			WithVolume(rwDir + ":/mnt/rw:rw").
			Run(script)

		// Assert
		assert.Contains(t, out, "default=ro")
		assert.Contains(t, out, "opted=rw")
	})

	t.Run("sandbox dir on disk is the tool user's own disk and keeps its files", func(t *testing.T) {
		t.Parallel()

		// Arrange
		run := platform.NewToolRun(t).InMicrosandbox().WithSandboxDirs("cache").OnDisk()
		removeDisksOf(t, run.Dir())

		// Act
		first := run.Run(diskScript("/workspace/cache"))
		second := run.Run("ls -A /workspace/cache")

		// Assert
		assert.Contains(t, first, "owner=same")
		assert.Contains(t, first, "entries=0")
		assert.Contains(t, first, "type=ext")
		assert.Contains(t, second, "marker")
	})

	t.Run("limits apply to the vm", func(t *testing.T) {
		t.Parallel()

		// Act
		out := platform.NewToolRun(t).
			InMicrosandbox().
			Run("echo cpus=$(nproc); awk '/MemTotal/ { print \"memkb=\" $2 }' /proc/meminfo")

		// Assert
		// msb takes whole CPUs, so the work dir's 1.5 rounds up
		assert.Contains(t, out, "cpus=2")
		memKB := valueAfter(t, out, "memkb=")
		limitMB, err := strconv.Atoi(strings.TrimSuffix(platform.Memory, "m"))
		require.NoError(t, err)
		// The guest sees a few percent more than the limit
		limitKB := float64(limitMB * 1024)
		assert.InDelta(t, limitKB, float64(memKB), limitKB*0.1)
	})

	t.Run("allowlist blocks other hosts", func(t *testing.T) {
		t.Parallel()

		platform.SkipWithoutInternet(t, "example.com")
		script := reachableScript("allowed", "https://example.com") + "; " + reachableScript("other", "https://example.org")
		for _, tc := range []struct {
			name string
			run  func(t *testing.T) *platform.ToolRun
		}{
			{
				name: "with agentic-proxy by default",
				run:  platform.NewToolRun,
			},
			{
				name: "with msb rules",
				run: func(t *testing.T) *platform.ToolRun {
					return platform.NewToolRun(t).WithProxyBackend("native")
				},
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				// Arrange
				run := tc.run(t).
					InMicrosandbox().
					Allowing("example.com")

				// Act
				out := run.Run(script)

				// Assert
				assert.Contains(t, out, "allowed=ok")
				assert.Contains(t, out, "other=blocked")
			})
		}
	})

	t.Run("without the proxy blocks the host", func(t *testing.T) {
		t.Parallel()

		// Arrange
		platform.SkipWithoutInternet(t, "example.com")
		script := reachableScript("public", "https://example.com") + "; " + reachableScript("host", serveHost(t))

		// Act
		out := platform.NewToolRun(t).
			InMicrosandbox().
			WithoutProxy().
			Run(script)

		// Assert
		assert.Contains(t, out, "public=ok")
		assert.Contains(t, out, "host=blocked")
	})

	t.Run("second run reuses the loaded image", func(t *testing.T) {
		t.Parallel()

		// Arrange
		platform.NewToolRun(t).
			InMicrosandbox().
			Run("true")

		// Act
		out := platform.NewToolRun(t).
			InMicrosandbox().
			Run("true")

		// Assert
		assert.NotContains(t, out, "into microsandbox")
	})
}
