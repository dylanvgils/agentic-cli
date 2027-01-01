package run

import (
	"net"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/infra/platform"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_checkWorkspace(t *testing.T) {
	home := stubHome(t)
	toolHome := t.TempDir()
	linked := filepath.Join(t.TempDir(), "linked")
	require.NoError(t, os.Symlink(filepath.Join(home, ".ssh"), linked))

	const hint = "; run agentic in a project directory instead"
	for _, tc := range []struct {
		name    string
		dir     string
		wantErr string
	}{
		{
			name:    "filesystem root",
			dir:     "/",
			wantErr: "can't use / as the workspace: it's the root of the filesystem" + hint,
		},
		{
			name:    "home dir",
			dir:     home,
			wantErr: "can't use " + home + " as the workspace: it is or contains your home directory" + hint,
		},
		{
			name:    "parent of the home dir",
			dir:     filepath.Dir(home),
			wantErr: "can't use " + filepath.Dir(home) + " as the workspace: it is or contains your home directory" + hint,
		},
		{
			name:    "secret dir",
			dir:     filepath.Join(home, ".aws"),
			wantErr: "can't use " + filepath.Join(home, ".aws") + " as the workspace: it's in " + filepath.Join(home, ".aws") + ", which can hold secrets" + hint,
		},
		{
			name:    "dir in a secret dir",
			dir:     filepath.Join(home, ".config", "example"),
			wantErr: "can't use " + filepath.Join(home, ".config", "example") + " as the workspace: it's in " + filepath.Join(home, ".config") + ", which can hold secrets" + hint,
		},
		{
			name:    "link to a secret dir",
			dir:     linked,
			wantErr: "can't use " + linked + " as the workspace: it's in " + filepath.Join(home, ".ssh") + ", which can hold secrets" + hint,
		},
		{
			name:    "system dir",
			dir:     "/etc",
			wantErr: "can't use /etc as the workspace: it overlaps the system directory /etc" + hint,
		},
		{
			name:    "dir in a system dir",
			dir:     "/usr/example",
			wantErr: "can't use /usr/example as the workspace: it overlaps the system directory /usr" + hint,
		},
		{
			name:    "var itself",
			dir:     "/var",
			wantErr: "can't use /var as the workspace: it's the system directory /var" + hint,
		},
		{
			name:    "tool logins",
			dir:     filepath.Join(toolHome, "tools"),
			wantErr: "can't use " + filepath.Join(toolHome, "tools") + " as the workspace: it overlaps " + toolHome + ", which holds agentic's data and the tools' logins" + hint,
		},
		{
			name: "project in the home dir",
			dir:  filepath.Join(home, "project"),
		},
		{
			name: "project below srv",
			dir:  "/srv/project",
		},
		{
			name: "project below opt",
			dir:  "/opt/project",
		},
		{
			name: "project below var",
			dir:  "/var/www/project",
		},
		{
			name: "project below tmp",
			dir:  "/tmp/project",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			err := checkWorkspace(tc.dir, toolHome)

			// Assert
			if tc.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.EqualError(t, err, tc.wantErr)
		})
	}

	t.Run("dir holding a docker socket", func(t *testing.T) {
		// Arrange
		dir := shortTempDir(t)
		socket := listenSocket(t, dir, "docker.sock")

		// Act
		err := checkWorkspace(dir, toolHome)

		// Assert
		require.EqualError(t, err, "can't use "+dir+" as the workspace: it would expose the container runtime socket "+socket+", which gives root on this machine"+hint)
	})
}

func Test_checkWorkspace_blockedWorkspaces(t *testing.T) {
	home := stubHome(t)
	private := filepath.Join(home, "documents", "private")
	require.NoError(t, os.MkdirAll(private, 0o700))
	linked := filepath.Join(t.TempDir(), "linked")
	require.NoError(t, os.Symlink(private, linked))

	toolHome := t.TempDir()
	configFile := blockWorkspace(t, toolHome, "~/documents/private")

	refused := func(dir string) string {
		return "can't use " + dir + " as the workspace: it overlaps " + private +
			", which blocked_workspaces in " + configFile + " lists; run agentic in a project directory instead"
	}
	for _, tc := range []struct {
		name    string
		dir     string
		wantErr string
	}{
		{
			name:    "listed dir",
			dir:     private,
			wantErr: refused(private),
		},
		{
			name:    "dir in a listed dir",
			dir:     filepath.Join(private, "ssh"),
			wantErr: refused(filepath.Join(private, "ssh")),
		},
		{
			name:    "parent of a listed dir",
			dir:     filepath.Dir(private),
			wantErr: refused(filepath.Dir(private)),
		},
		{
			name:    "link to a listed dir",
			dir:     linked,
			wantErr: refused(linked),
		},
		{
			name: "dir whose name starts the same",
			dir:  private + "-old",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			err := checkWorkspace(tc.dir, toolHome)

			// Assert
			if tc.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.EqualError(t, err, tc.wantErr)
		})
	}

	t.Run("unusable agentic.json", func(t *testing.T) {
		// Arrange
		brokenHome := t.TempDir()
		path := blockWorkspace(t, brokenHome, "private")

		// Act
		err := checkWorkspace(filepath.Join(home, "project"), brokenHome)

		// Assert
		require.EqualError(t, err, path+`: blocked_workspaces path "private" must be absolute or start with ~`)
	})
}

func Test_checkUserMount(t *testing.T) {
	home := stubHome(t)
	toolHome := t.TempDir()
	blockWorkspace(t, toolHome, "~/private")
	movedTools := t.TempDir()
	require.NoError(t, os.Symlink(movedTools, filepath.Join(toolHome, "tools")))
	socketDir := shortTempDir(t)
	socket := listenSocket(t, socketDir, "podman.sock")
	linkedSocket := filepath.Join(t.TempDir(), "link")
	require.NoError(t, os.Symlink(socket, linkedSocket))

	overlap := func(host, path string) string {
		return "mount " + host + " would expose " + path + ", which holds agentic's data and the tools' logins; mount a path that doesn't overlap it"
	}
	exposes := func(host, path string) string {
		return "mount " + host + " would expose the container runtime socket " + path + ", which gives root on this machine; use --dind to give the tool Docker"
	}
	for _, tc := range []struct {
		name    string
		host    string
		wantErr string
	}{
		{
			name:    "tool logins",
			host:    filepath.Join(toolHome, "tools", "claude"),
			wantErr: overlap(filepath.Join(toolHome, "tools", "claude"), toolHome),
		},
		{
			name:    "own dir in the agentic home",
			host:    filepath.Join(toolHome, "custom"),
			wantErr: overlap(filepath.Join(toolHome, "custom"), toolHome),
		},
		{
			name:    "parent of the agentic home",
			host:    filepath.Dir(toolHome),
			wantErr: overlap(filepath.Dir(toolHome), toolHome),
		},
		{
			name:    "real path of a linked tools dir",
			host:    movedTools,
			wantErr: overlap(movedTools, filepath.Join(toolHome, "tools")),
		},
		{
			name:    "default docker socket, also when missing",
			host:    "/var/run/docker.sock",
			wantErr: exposes("/var/run/docker.sock", "/var/run/docker.sock"),
		},
		{
			name:    "raw docker socket in the Docker Desktop VM",
			host:    "/var/run/docker.sock.raw",
			wantErr: exposes("/var/run/docker.sock.raw", "/var/run/docker.sock.raw"),
		},
		{
			name:    "dir of a default socket, also when missing",
			host:    "/run/podman",
			wantErr: exposes("/run/podman", "/run/podman/podman.sock"),
		},
		{
			name:    "desktop socket in the home dir, also when missing",
			host:    filepath.Join(home, ".docker", "run", "docker.sock"),
			wantErr: exposes(filepath.Join(home, ".docker", "run", "docker.sock"), filepath.Join(home, ".docker", "run", "docker.sock")),
		},
		{
			name:    "podman socket elsewhere",
			host:    socket,
			wantErr: exposes(socket, socket),
		},
		{
			name:    "dir holding a socket",
			host:    socketDir,
			wantErr: exposes(socketDir, socket),
		},
		{
			name:    "link to a socket",
			host:    linkedSocket,
			wantErr: exposes(linkedSocket, socket),
		},
		{
			name: "secret dir the user chose",
			host: filepath.Join(home, ".ssh"),
		},
		{
			name: "missing path",
			host: filepath.Join(home, "missing"),
		},
		{
			name: "dir in blocked_workspaces",
			host: filepath.Join(home, "private"),
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			err := checkUserMount(tc.host, toolHome)

			// Assert
			if tc.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.EqualError(t, err, tc.wantErr)
		})
	}

	t.Run("dir above a known socket", func(t *testing.T) {
		// Arrange
		short := shortTempDir(t)
		t.Setenv("HOME", short)
		profile := filepath.Join(short, ".colima", "default")
		require.NoError(t, os.MkdirAll(profile, 0o700))
		known := listenSocket(t, profile, "docker.sock")

		// Act
		err := checkUserMount(short, toolHome)

		// Assert
		require.EqualError(t, err, exposes(short, known))
	})

	t.Run("socket from DOCKER_HOST", func(t *testing.T) {
		// Arrange
		t.Setenv("DOCKER_HOST", "unix:///example/engine")

		// Act
		err := checkUserMount("/example/engine", toolHome)

		// Assert
		require.EqualError(t, err, exposes("/example/engine", "/example/engine"))
	})
}

func Test_checkHostUser(t *testing.T) {
	for _, tc := range []struct {
		name    string
		uid     int
		dryRun  bool
		wantErr string
	}{
		{
			name:    "root is refused",
			wantErr: "agentic run refuses to run as root, as the tool would get root's access to your files; run agentic as a regular user",
		},
		{
			name:   "root may do a dry run",
			dryRun: true,
		},
		{
			name: "regular user may run",
			uid:  1000,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			user := platform.User{UID: tc.uid}

			// Act
			err := checkHostUser(user, tc.dryRun)

			// Assert
			if tc.wantErr == "" {
				assert.NoError(t, err)
				return
			}
			assert.EqualError(t, err, tc.wantErr)
		})
	}
}

// stubHome makes a fresh dir with a .ssh the home dir and returns its real path.
func stubHome(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on windows")
	}

	home, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	require.NoError(t, os.Mkdir(filepath.Join(home, ".ssh"), 0o700))
	t.Setenv("HOME", home)
	return home
}

// shortTempDir returns a temp dir short enough for a socket path.
func shortTempDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "sock")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	resolved, err := filepath.EvalSymlinks(dir)
	require.NoError(t, err)
	return resolved
}

// listenSocket opens a unix socket called name in dir and returns its path.
func listenSocket(t *testing.T, dir, name string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	listener, err := net.Listen("unix", path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	return path
}
