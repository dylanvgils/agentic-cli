package run

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/config/agentichome"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/infra/platform"
)

// secretDirs are the dirs in the home dir that can hold logins and keys.
var secretDirs = []string{
	".ssh",
	".gnupg",
	".aws",
	".azure",
	".kube",
	".docker",
	".config",
}

// sharedSystemDirs are system dirs that can have projects below them, e.g. /var/www.
var sharedSystemDirs = []string{
	"/var",
	"/run",
}

// runtimeSockets are the default sockets of container runtimes.
var runtimeSockets = []string{
	"/var/run/docker.sock",
	"/var/run/docker.sock.raw",
	"/run/docker.sock",
	"/run/docker.sock.raw",
	"/run/containerd/containerd.sock",
	"/run/k3s/containerd/containerd.sock",
	"/run/podman/podman.sock",
	"/var/run/containerd/containerd.sock",
	"/var/run/podman/podman.sock",
}

// userRuntimeSockets are the sockets of rootless runtimes, in $XDG_RUNTIME_DIR.
var userRuntimeSockets = []string{
	"docker.sock",
	"docker/containerd/containerd.sock",
	"podman/podman.sock",
}

// homeRuntimeSockets are globs for the sockets desktop runtimes create in the home dir.
var homeRuntimeSockets = []string{
	".docker/run/docker.sock",
	".docker/desktop/docker.sock",
	".colima/docker.sock",
	".colima/*/docker.sock",
	".colima/*/containerd.sock",
	".config/colima/*/docker.sock",
	".rd/docker.sock",
	"Library/Containers/com.docker.docker/Data/docker.raw.sock",
	".orbstack/run/docker.sock",
	".lima/*/sock/docker.sock",
	".local/share/containers/podman/machine/podman.sock",
	".local/share/containers/podman/machine/*/podman.sock",
}

// checkWorkspace refuses a risky dir and one the user blocked in agentic.json.
func checkWorkspace(dir, toolHome string) error {
	reason, err := workspaceRisk(dir, toolHome)
	if err != nil {
		return err
	}

	if reason != "" {
		return fmt.Errorf("can't use %s as the workspace: %s; run agentic in a project directory instead", dir, reason)
	}

	return nil
}

// checkUserMount refuses a host path that overlaps toolHome or exposes a runtime socket.
func checkUserMount(host, toolHome string) error {
	if path, ok := overlapsToolHome(host, toolHome); ok {
		return fmt.Errorf("mount %s would expose %s, which holds agentic's data and the tools' logins; mount a path that doesn't overlap it", host, path)
	}

	if socket, ok := exposedSocket(host); ok {
		return fmt.Errorf("mount %s would expose the container runtime socket %s, which gives root on this machine; use --dind to give the tool Docker", host, socket)
	}

	return nil
}

// checkHostUser refuses a real run as root.
func checkHostUser(u platform.User, dryRun bool) error {
	if u.UID == 0 && !dryRun {
		return errors.New("agentic run refuses to run as root, as the tool would get root's access to your files; run agentic as a regular user")
	}
	return nil
}

// workspaceRisk returns why dir can't be the workspace, empty when it can.
func workspaceRisk(dir, toolHome string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}

	if resolved := resolveExisting(abs); filepath.Dir(resolved) == resolved {
		return "it's the root of the filesystem", nil
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find the home directory: %w; set it to run agentic", err)
	}
	if within(home, dir) {
		return "it is or contains your home directory", nil
	}

	if secret, ok := findRoot(dir, inDir(home, secretDirs)); ok {
		return fmt.Sprintf("it's in %s, which can hold secrets", secret), nil
	}

	if system, ok := overlappingPath(dir, systemDirs()); ok {
		return fmt.Sprintf("it overlaps the system directory %s", system), nil
	}

	if shared, ok := samePath(dir, sharedSystemDirs); ok {
		return fmt.Sprintf("it's the system directory %s", shared), nil
	}

	if path, ok := overlapsToolHome(dir, toolHome); ok {
		return fmt.Sprintf("it overlaps %s, which holds agentic's data and the tools' logins", path), nil
	}

	if socket, ok := exposedSocket(dir); ok {
		return fmt.Sprintf("it would expose the container runtime socket %s, which gives root on this machine", socket), nil
	}

	return blockedRisk(dir, toolHome)
}

// blockedRisk returns why toolHome's agentic.json blocks dir, empty when it doesn't.
func blockedRisk(dir, toolHome string) (string, error) {
	cfg, err := agentichome.LoadConfig(toolHome)
	if err != nil {
		return "", err
	}

	configFile := agentichome.ConfigFile(toolHome)
	blocked, err := cfg.BlockedWorkspaceDirs()
	if err != nil {
		return "", fmt.Errorf("%s: %w", configFile, err)
	}

	path, ok := overlappingPath(dir, blocked)
	if !ok {
		return "", nil
	}

	return fmt.Sprintf("it overlaps %s, which blocked_workspaces in %s lists", path, configFile), nil
}

// systemDirs returns the host's system dirs, which never have projects in them.
func systemDirs() []string {
	switch runtime.GOOS {
	case "windows":
		return setEnvPaths("SystemRoot", "ProgramFiles", "ProgramFiles(x86)", "ProgramData")
	case goosDarwin:
		return []string{
			"/etc",
			"/usr",
			"/bin",
			"/sbin",
			"/dev",
			"/System",
			"/Library",
		}
	default:
		return []string{
			"/etc",
			"/usr",
			"/bin",
			"/sbin",
			"/lib",
			"/lib32",
			"/lib64",
			"/boot",
			"/dev",
			"/proc",
			"/sys",
		}
	}
}

// setEnvPaths returns the values of the env vars in names that are set.
func setEnvPaths(names ...string) []string {
	var paths []string
	for _, name := range names {
		if path := os.Getenv(name); path != "" {
			paths = append(paths, path)
		}
	}
	return paths
}

// overlapsToolHome returns toolHome, or its possibly linked tools dir, if host overlaps it.
func overlapsToolHome(host, toolHome string) (string, bool) {
	paths := []string{
		toolHome,
		filepath.Join(toolHome, tools.ToolsDirName),
	}
	return overlappingPath(host, paths)
}

// overlappingPath returns the first of paths that contains or is inside path.
func overlappingPath(path string, paths []string) (string, bool) {
	return findPath(paths, func(other string) bool {
		return within(path, other) || within(other, path)
	})
}

// samePath returns the first of paths that is path.
func samePath(path string, paths []string) (string, bool) {
	return findPath(paths, func(other string) bool {
		return within(path, other) && within(other, path)
	})
}

// findPath returns the first of paths that match accepts.
func findPath(paths []string, match func(string) bool) (string, bool) {
	i := slices.IndexFunc(paths, match)
	if i == -1 {
		return "", false
	}
	return paths[i], true
}

// exposedSocket returns the container runtime socket that host is or holds.
func exposedSocket(host string) (string, bool) {
	known := knownSockets()
	if socket, ok := findRoot(host, known); ok {
		return socket, true
	}

	// A missing default socket can still exist in the daemon's VM
	inVM, ok := findPath(runtimeSockets, func(socket string) bool {
		_, same := samePath(host, []string{filepath.Dir(socket)})
		return same
	})
	if ok {
		return inVM, true
	}

	held, ok := findPath(known, func(socket string) bool {
		return within(socket, host) && exists(socket)
	})
	if ok {
		return held, true
	}
	return namedSocket(host)
}

// knownSockets returns where container runtimes put their sockets on this host.
func knownSockets() []string {
	sockets := slices.Clone(runtimeSockets)
	if socket, ok := strings.CutPrefix(os.Getenv("DOCKER_HOST"), "unix://"); ok && socket != "" {
		sockets = append(sockets, socket)
	}

	if dir := os.Getenv("XDG_RUNTIME_DIR"); dir != "" {
		sockets = append(sockets, inDir(dir, userRuntimeSockets)...)
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return sockets
	}

	for _, pattern := range homeRuntimeSockets {
		if !isGlob(pattern) {
			sockets = append(sockets, inDir(home, []string{pattern})...)
			continue
		}

		matches, _ := fs.Glob(os.DirFS(home), pattern)
		sockets = append(sockets, inDir(home, matches)...)
	}
	return sockets
}

// namedSocket returns the socket named after a runtime that host is or directly holds.
func namedSocket(host string) (string, bool) {
	abs, err := filepath.Abs(host)
	if err != nil {
		return "", false
	}

	resolved := resolveExisting(abs)
	info, err := os.Stat(resolved)
	if err != nil {
		return "", false
	}

	if isRuntimeSocket(fs.FileInfoToDirEntry(info)) {
		return resolved, true
	}

	entries, _ := os.ReadDir(resolved)
	i := slices.IndexFunc(entries, isRuntimeSocket)
	if i == -1 {
		return "", false
	}
	return filepath.Join(resolved, entries[i].Name()), true
}

// isRuntimeSocket reports whether entry is a socket named after a container runtime.
func isRuntimeSocket(entry fs.DirEntry) bool {
	if entry.Type()&fs.ModeSocket == 0 {
		return false
	}
	return slices.ContainsFunc([]string{"docker", "containerd", "podman"}, func(name string) bool {
		return strings.Contains(entry.Name(), name)
	})
}

// exists reports whether path exists, also when it can't be read.
func exists(path string) bool {
	_, err := os.Lstat(path)
	return !errors.Is(err, fs.ErrNotExist)
}

// inDir returns the slash-separated names as paths in dir.
func inDir(dir string, names []string) []string {
	paths := make([]string, len(names))
	for i, name := range names {
		paths[i] = filepath.Join(dir, filepath.FromSlash(name))
	}
	return paths
}
