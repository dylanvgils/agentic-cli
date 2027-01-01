package run

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agentichome"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/infra/secretstore"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_mountSet_hostPaths(t *testing.T) {
	// Arrange
	home := t.TempDir()
	t.Setenv("HOME", home)
	mounts := mountSet{
		mounts: []sandbox.Mount{
			{Source: "agentic-cache", Target: "/cache", Named: true},
			{Source: filepath.Join(home, "token"), Target: "/token"},
			{Source: filepath.Join(home, "other"), Target: "/run/other"},
		},
		toolHome: t.TempDir(),
	}

	// Act
	paths := mounts.hostPaths()

	// Assert
	assert.Equal(t, []string{filepath.Join(home, "token"), filepath.Join(home, "other")}, paths)
}

func Test_newMountSet(t *testing.T) {
	ws := chdirSymlinkWorkspace(t)

	t.Run("checked mounts are kept", func(t *testing.T) {
		// Arrange
		c := newTestRunConfig(t)
		c.Mounts.Base = parseMounts(t, "", "$PWD/real:/data")

		// Act
		mounts, err := newMountSet(c, runFiles{}, nil)

		// Assert
		require.NoError(t, err)
		assert.Contains(t, mounts.mounts, c.Mounts.Base[0])
	})

	t.Run("mount through a workspace symlink is refused", func(t *testing.T) {
		// Arrange
		c := newTestRunConfig(t)
		c.Mounts.Base = parseMounts(t, "", "$PWD/link:/data")

		// Act
		_, err := newMountSet(c, runFiles{}, nil)

		// Assert
		assert.ErrorContains(t, err, "goes through workspace symlink "+filepath.Join(ws.dir, "link"))
	})
}

func Test_mountSet_checkMounts(t *testing.T) {
	chdirSymlinkWorkspace(t)
	toolHome := t.TempDir()

	t.Run("plain workspace mounts pass", func(t *testing.T) {
		// Arrange
		mounts := mountSet{mounts: parseMounts(t, toolHome, "$PWD:/workspace", "$PWD/real:/data"), toolHome: toolHome}

		// Act
		err := mounts.checkMounts()

		// Assert
		assert.NoError(t, err)
	})

	t.Run("mount exposing agentic.json is refused", func(t *testing.T) {
		// Arrange
		mounts := mountSet{mounts: parseMounts(t, toolHome, "$TOOL_HOME:/agentic"), toolHome: toolHome}

		// Act
		err := mounts.checkMounts()

		// Assert
		assert.ErrorContains(t, err, "would expose")
	})

	t.Run("user mount in the agentic home is refused", func(t *testing.T) {
		// Arrange
		mount, err := sandbox.ParseUserMount("$TOOL_HOME/tools:/tools:rw", toolHome, "/home/agent")
		require.NoError(t, err)
		mounts := mountSet{mounts: []sandbox.Mount{mount}, toolHome: toolHome}

		// Act
		err = mounts.checkMounts()

		// Assert
		assert.ErrorContains(t, err, "mount "+filepath.Join(toolHome, "tools")+" would expose "+toolHome)
	})

	t.Run("agentic's own mount of a tool's state passes", func(t *testing.T) {
		// Arrange
		mounts := mountSet{mounts: parseMounts(t, toolHome, "$TOOL_HOME/tools/claude:/state"), toolHome: toolHome}

		// Act
		err := mounts.checkMounts()

		// Assert
		assert.NoError(t, err)
	})
}

func Test_mountSet_checkResolvable(t *testing.T) {
	toolHome := t.TempDir()

	t.Run("missing path is accepted", func(t *testing.T) {
		// Arrange
		mounts := mountSet{
			mounts:   parseMounts(t, toolHome, filepath.Join(t.TempDir(), "missing", "dir")+":/data"),
			toolHome: toolHome,
		}

		// Act
		err := mounts.checkResolvable()

		// Assert
		assert.NoError(t, err)
	})

	t.Run("path that can't be resolved is refused", func(t *testing.T) {
		// Arrange
		host := stubUnresolvablePath(t)
		mounts := mountSet{mounts: parseMounts(t, toolHome, host+":/h:rw"), toolHome: toolHome}

		// Act
		err := mounts.checkResolvable()

		// Assert
		assert.ErrorContains(t, err, "mount "+host+" can't be resolved")
	})

	t.Run("proc path is refused", func(t *testing.T) {
		// Arrange
		if runtime.GOOS == "windows" {
			t.Skip("no /proc on windows")
		}
		mounts := mountSet{mounts: parseMounts(t, toolHome, "/proc/1/root/home:/home"), toolHome: toolHome}

		// Act
		err := mounts.checkResolvable()

		// Assert
		assert.EqualError(t, err, "mount /proc/1/root/home goes through /proc; mount the real path instead")
	})

	t.Run("link into proc is refused", func(t *testing.T) {
		// Arrange
		if runtime.GOOS != "linux" {
			t.Skip("needs /proc")
		}
		link := filepath.Join(t.TempDir(), "fd")
		require.NoError(t, os.Symlink("/proc/self/fd", link))
		mounts := mountSet{mounts: parseMounts(t, toolHome, link+":/fd"), toolHome: toolHome}

		// Act
		err := mounts.checkResolvable()

		// Assert
		assert.ErrorContains(t, err, "goes through /proc")
	})
}

func Test_mountSet_checkSymlinks(t *testing.T) {
	ws := chdirSymlinkWorkspace(t)
	toolHome := t.TempDir()

	t.Run("file through a workspace symlink is refused", func(t *testing.T) {
		// Arrange
		mounts := mountSet{mounts: parseMounts(t, toolHome, "$PWD/escape/id_ed25519:/key"), toolHome: toolHome}

		// Act
		err := mounts.checkSymlinks()

		// Assert
		assert.EqualError(t, err, "mount "+filepath.Join(ws.dir, "escape", "id_ed25519")+" goes through workspace symlink "+filepath.Join(ws.dir, "escape")+"; mount the real path instead")
	})

	t.Run("named volume is not a path", func(t *testing.T) {
		// Arrange
		require.NoError(t, os.Symlink(ws.outside, filepath.Join(ws.dir, "agentic-cache")))
		mounts := mountSet{mounts: parseMounts(t, toolHome, "agentic-cache:/cache"), toolHome: toolHome}

		// Act
		err := mounts.checkSymlinks()

		// Assert
		assert.NoError(t, err)
	})
}

func Test_mountSet_checkConfigNotMounted(t *testing.T) {
	toolHome := t.TempDir()
	store := secretstore.Dir(toolHome)
	require.NoError(t, os.Mkdir(store, 0o700))

	for _, tc := range []struct {
		name    string
		spec    string
		wantErr string
	}{
		{
			name: "mount beside agentic.json and the store is accepted",
			spec: "$TOOL_HOME/tools/claude/data:$CONTAINER_HOME/.claude",
		},
		{
			name:    "mount containing agentic.json is refused",
			spec:    "$TOOL_HOME:/agentic",
			wantErr: "mount " + toolHome + " would expose " + agentichome.ConfigFile(toolHome) + " to the tool container; mount a path that doesn't overlap it",
		},
		{
			name:    "mount of state.json itself is refused",
			spec:    "$TOOL_HOME/state.json:/state.json",
			wantErr: "mount " + agentichome.StateFile(toolHome) + " would expose " + agentichome.StateFile(toolHome) + " to the tool container; mount a path that doesn't overlap it",
		},
		{
			name:    "mount inside the secret store is refused",
			spec:    "$TOOL_HOME/secrets/github:/github",
			wantErr: "mount " + filepath.Join(store, "github") + " would expose " + store + " to the tool container; mount a path that doesn't overlap it",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			mounts := mountSet{mounts: parseMounts(t, toolHome, tc.spec), toolHome: toolHome}

			// Act
			err := mounts.checkConfigNotMounted()

			// Assert
			if tc.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.EqualError(t, err, tc.wantErr)
		})
	}

	t.Run("workspace mount of a cwd inside the secret store is refused", func(t *testing.T) {
		// Arrange
		t.Chdir(store)
		mounts := mountSet{mounts: parseMounts(t, toolHome, "$PWD:/workspace"), toolHome: toolHome}

		// Act
		err := mounts.checkConfigNotMounted()

		// Assert
		require.ErrorContains(t, err, " would expose "+store+" to the tool container")
	})
}

func Test_runMountList(t *testing.T) {
	// Arrange
	base := sandbox.Mount{Source: "/flag", Target: "/flag"}
	stateFile := sandbox.Mount{
		Source: filepath.Join("/tool-home", tools.ToolsDirName, "testtool", "state.json"),
		Target: "/state.json",
	}
	c := runConfig{
		Tool: tools.Tool{
			Name:    "testtool",
			Runtime: tools.Runtime{StateFiles: []tools.StateFile{{Path: "state.json"}}},
		},
		Homes:  homes{Tool: "/tool-home", Container: "/home/agent"},
		Mounts: runMounts{Base: []sandbox.Mount{base, stateFile}},
	}
	files := runFiles{Instructions: "/snapshot.md:$CONTAINER_HOME/instructions.md"}

	// Act
	result, err := runMountList(c, files, []string{"$TOOL_HOME/marketplace:/marketplace:ro"})

	// Assert
	require.NoError(t, err)
	assert.Equal(t, []sandbox.Mount{
		base,
		{
			Source: stateFile.Source,
			Target: stateFile.Target,
			File:   true,
		},
		{Source: "/tool-home/marketplace", Target: "/marketplace", ReadOnly: true},
		{
			Source: "/snapshot.md",
			Target: "/home/agent/instructions.md",
			File:   true,
		},
	}, result)
}

func Test_recheckMounts(t *testing.T) {
	ws := chdirSymlinkWorkspace(t)

	t.Run("unchanged mounts pass", func(t *testing.T) {
		// Arrange
		rs := sandbox.RunSpec{ToolHome: t.TempDir(), Mounts: parseMounts(t, "", "$PWD/real:/data:ro")}

		// Act
		err := recheckMounts(rs)

		// Assert
		assert.NoError(t, err)
	})

	t.Run("dir swapped for a symlink after the check is refused", func(t *testing.T) {
		// Arrange
		data := filepath.Join(ws.dir, "data")
		require.NoError(t, os.Mkdir(data, 0o700))
		rs := sandbox.RunSpec{ToolHome: t.TempDir(), Mounts: parseMounts(t, "", "$PWD/data:/data:ro")}
		require.NoError(t, recheckMounts(rs))
		require.NoError(t, os.Remove(data))
		require.NoError(t, os.Symlink(ws.outside, data))

		// Act
		err := recheckMounts(rs)

		// Assert
		assert.EqualError(t, err, "mounts changed after the run was checked: mount "+data+" goes through workspace symlink "+data+"; mount the real path instead")
	})

	t.Run("workspace that became the home dir after the check is refused", func(t *testing.T) {
		// Arrange
		rs := sandbox.RunSpec{ToolHome: t.TempDir(), Mounts: parseMounts(t, "", "$PWD:/workspace")}
		require.NoError(t, recheckMounts(rs))
		t.Setenv("HOME", ws.dir)

		// Act
		err := recheckMounts(rs)

		// Assert
		assert.ErrorContains(t, err, "mounts changed after the run was checked: can't use "+ws.dir+" as the workspace")
	})

	t.Run("workspace blocked after the check is refused", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		rs := sandbox.RunSpec{ToolHome: home, Mounts: parseMounts(t, "", "$PWD:/workspace")}
		require.NoError(t, recheckMounts(rs))
		configFile := blockWorkspace(t, home, ws.dir)

		// Act
		err := recheckMounts(rs)

		// Assert
		assert.EqualError(t, err, "mounts changed after the run was checked: can't use "+ws.dir+" as the workspace: it overlaps "+ws.dir+", which blocked_workspaces in "+configFile+" lists; run agentic in a project directory instead")
	})

	t.Run("user mount that became a socket after the check is refused", func(t *testing.T) {
		// Arrange
		dir := shortTempDir(t)
		mount := sandbox.Mount{Source: dir, Target: "/data", User: true}
		rs := sandbox.RunSpec{ToolHome: t.TempDir(), Mounts: []sandbox.Mount{mount}}
		require.NoError(t, recheckMounts(rs))
		listenSocket(t, dir, "docker.sock")

		// Act
		err := recheckMounts(rs)

		// Assert
		assert.ErrorContains(t, err, "mounts changed after the run was checked: mount "+dir+" would expose the container runtime socket")
	})

	t.Run("sandbox dir swapped for a symlink after the check is refused", func(t *testing.T) {
		// Arrange
		m := sandboxDirMount(ws.dir, "modules")
		rs := sandbox.RunSpec{ToolHome: t.TempDir(), Mounts: []sandbox.Mount{m}}
		require.NoError(t, recheckMounts(rs))
		link := filepath.Join(ws.dir, "modules")
		require.NoError(t, os.Symlink(ws.outside, link))

		// Act
		err := recheckMounts(rs)

		// Assert
		assert.EqualError(t, err, "mounts changed after the run was checked: sandbox dir modules goes through workspace symlink "+link)
	})
}

func Test_within(t *testing.T) {
	t.Run("sibling with a shared prefix is outside", func(t *testing.T) {
		// Arrange
		root := filepath.Join(t.TempDir(), "data")

		// Act
		result := within(root+"-other", root)

		// Assert
		assert.False(t, result)
	})

	t.Run("root itself is within", func(t *testing.T) {
		// Arrange
		root := t.TempDir()

		// Act
		result := within(root, root)

		// Assert
		assert.True(t, result)
	})

	t.Run("missing path under a symlinked parent resolves through it", func(t *testing.T) {
		// Arrange
		if runtime.GOOS == "windows" {
			t.Skip("symlinks need privileges on windows")
		}
		target := t.TempDir()
		link := filepath.Join(t.TempDir(), "link")
		require.NoError(t, os.Symlink(target, link))

		// Act
		result := within(filepath.Join(link, "missing", "file"), target)

		// Assert
		assert.True(t, result)
	})
}

func Test_isInside(t *testing.T) {
	t.Run("parent references are outside", func(t *testing.T) {
		for _, rel := range []string{"..", filepath.Join("..", "x")} {
			// Act
			inside := isInside(rel)

			// Assert
			assert.False(t, inside, rel)
		}
	})

	t.Run("name starting with dots is inside", func(t *testing.T) {
		// Act
		inside := isInside("..foo")

		// Assert
		assert.True(t, inside)
	})
}

func Test_resolveExisting(t *testing.T) {
	// Arrange
	host := stubUnresolvablePath(t)

	// Act
	resolved := resolveExisting(host)

	// Assert
	assert.Equal(t, host, resolved)
}

func Test_resolvePrefix(t *testing.T) {
	t.Run("missing path resolves through its existing parent", func(t *testing.T) {
		// Arrange
		ws := chdirSymlinkWorkspace(t)

		// Act
		resolved, err := resolvePrefix(filepath.Join(ws.dir, "escape", "missing", "leaf"))

		// Assert
		require.NoError(t, err)
		assert.Equal(t, filepath.Join(ws.outside, "missing", "leaf"), resolved)
	})

	t.Run("error other than a missing path fails", func(t *testing.T) {
		// Arrange
		host := stubUnresolvablePath(t)

		// Act
		_, err := resolvePrefix(host)

		// Assert
		assert.ErrorIs(t, err, os.ErrPermission)
	})
}

func Test_isProcPath(t *testing.T) {
	t.Run("proc and paths below it match", func(t *testing.T) {
		// Act
		root, below := isProcPath("/proc"), isProcPath("/proc/1/root")

		// Assert
		assert.True(t, root)
		assert.True(t, below)
	})

	t.Run("name sharing the prefix does not match", func(t *testing.T) {
		// Act
		match := isProcPath("/processes")

		// Assert
		assert.False(t, match)
	})
}

func Test_pathForms(t *testing.T) {
	for _, tc := range []struct {
		name       string
		ignoreCase bool
		want       func(path string) string
	}{
		{
			name:       "ignoreCase lower-cases every form",
			ignoreCase: true,
			want:       strings.ToLower,
		},
		{
			name:       "without ignoreCase keeps the case",
			ignoreCase: false,
			want:       func(path string) string { return path },
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange - a resolved temp dir, so there's no symlinked form (macOS's /var)
			dir, err := filepath.EvalSymlinks(t.TempDir())
			require.NoError(t, err)
			path := filepath.Join(dir, "Secrets")

			// Act
			forms := pathForms(path, tc.ignoreCase)

			// Assert
			assert.Equal(t, []string{tc.want(path)}, forms)
		})
	}
}

func Test_trimDataVolume(t *testing.T) {
	for _, tc := range []struct {
		name string
		path string
		want string
	}{
		{
			name: "path on the data volume",
			path: "/System/Volumes/Data/work/project",
			want: "/work/project",
		},
		{
			name: "data volume itself",
			path: "/System/Volumes/Data",
			want: "/",
		},
		{
			name: "name sharing the prefix",
			path: "/System/Volumes/Database",
			want: "/System/Volumes/Database",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			trimmed := trimDataVolume(tc.path)

			// Assert
			assert.Equal(t, tc.want, trimmed)
		})
	}
}

func Test_workspaceSymlink(t *testing.T) {
	ws := chdirSymlinkWorkspace(t)

	t.Run("link that stays inside cwd is found", func(t *testing.T) {
		// Act
		link, ok := workspaceSymlink(filepath.Join(ws.dir, "link", "sub"), ws.dir)

		// Assert
		assert.True(t, ok)
		assert.Equal(t, filepath.Join(ws.dir, "link"), link)
	})

	t.Run("dangling link is found", func(t *testing.T) {
		// Arrange
		dangling := filepath.Join(ws.dir, "dangling")
		require.NoError(t, os.Symlink(filepath.Join(ws.outside, "missing"), dangling))

		// Act
		link, ok := workspaceSymlink(filepath.Join(dangling, "deep"), ws.dir)

		// Assert
		assert.True(t, ok)
		assert.Equal(t, dangling, link)
	})

	t.Run("plain path has none", func(t *testing.T) {
		// Act
		_, ok := workspaceSymlink(filepath.Join(ws.real, "missing"), ws.dir)

		// Assert
		assert.False(t, ok)
	})

	t.Run("link outside cwd is not checked", func(t *testing.T) {
		// Arrange
		outsideLink := filepath.Join(t.TempDir(), "link")
		require.NoError(t, os.Symlink(ws.outside, outsideLink))

		// Act
		_, ok := workspaceSymlink(outsideLink, ws.dir)

		// Assert
		assert.False(t, ok)
	})
}

func Test_workspaceRoot(t *testing.T) {
	cwd := t.TempDir()

	t.Run("path inside cwd has cwd as root", func(t *testing.T) {
		// Act
		root, ok := workspaceRoot(filepath.Join(cwd, "a"), cwd, false)

		// Assert
		assert.True(t, ok)
		assert.Equal(t, cwd, root)
	})

	t.Run("path through an alias of cwd has the alias as root", func(t *testing.T) {
		// Arrange
		if runtime.GOOS == "windows" {
			t.Skip("symlinks need privileges on windows")
		}
		alias := filepath.Join(t.TempDir(), "alias")
		require.NoError(t, os.Symlink(cwd, alias))

		// Act
		root, ok := workspaceRoot(filepath.Join(alias, "a"), cwd, false)

		// Assert
		assert.True(t, ok)
		assert.Equal(t, alias, root)
	})

	t.Run("case-insensitive filesystems ignore case", func(t *testing.T) {
		// Act
		root, ok := workspaceRoot(filepath.Join(strings.ToUpper(cwd), "a"), cwd, true)

		// Assert
		assert.True(t, ok)
		assert.Equal(t, strings.ToUpper(cwd), root)
	})

	t.Run("link back to cwd below it keeps the shallowest root", func(t *testing.T) {
		// Arrange
		if runtime.GOOS == "windows" {
			t.Skip("symlinks need privileges on windows")
		}
		require.NoError(t, os.Symlink(".", filepath.Join(cwd, "self")))

		// Act
		root, ok := workspaceRoot(filepath.Join(cwd, "self", "a"), cwd, false)

		// Assert
		assert.True(t, ok)
		assert.Equal(t, cwd, root)
	})

	t.Run("path outside cwd has no root", func(t *testing.T) {
		// Act
		_, ok := workspaceRoot(t.TempDir(), cwd, false)

		// Assert
		assert.False(t, ok)
	})
}
