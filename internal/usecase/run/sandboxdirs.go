package run

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/infra/hostfs"
	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// nodeModulesDir is only mounted next to a package.json.
const nodeModulesDir = "node_modules"

// unsafeVolumeChars matches characters a volume name can't have.
var unsafeVolumeChars = regexp.MustCompile(`[^a-zA-Z0-9_.-]`)

// sandboxDirMounts returns a volume for each dir that entries match, except those taken already mounts.
func sandboxDirMounts(entries []string, taken []sandbox.Mount) ([]sandbox.Mount, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	dirs, err := sandboxDirs(entries, cwd)
	if err != nil {
		return nil, err
	}

	var mounts []sandbox.Mount
	for _, dir := range dirs {
		m := sandboxDirMount(cwd, dir)
		if !hasTarget(taken, m.Target) {
			mounts = append(mounts, m)
		}
	}
	return mounts, nil
}

// sandboxDirMount returns the volume over dir in cwd.
func sandboxDirMount(cwd, dir string) sandbox.Mount {
	return sandbox.Mount{
		Source: sandboxVolumeName(cwd, dir),
		Target: path.Join(sandbox.WorkspaceContainerPath, dir),
		Named:  true,
	}
}

// createMountpoints creates the missing dirs under mounts, which Docker would create as root.
func createMountpoints(mounts []sandbox.Mount) error {
	if len(mounts) == 0 {
		return nil
	}

	// A root, so a planted link can't lead outside the workspace
	root, err := os.OpenRoot(".")
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()

	for _, m := range mounts {
		dir := strings.TrimPrefix(m.Target, sandbox.WorkspaceContainerPath+"/")
		if err := root.MkdirAll(dir, hostfs.Shared.Dir()); err != nil {
			return fmt.Errorf("create sandbox dir: %w", err)
		}
	}
	return nil
}

// sandboxDirs returns the dirs in cwd that entries match, each once.
func sandboxDirs(entries []string, cwd string) ([]string, error) {
	var dirs []string
	for _, entry := range entries {
		matches, err := matchSandboxDirs(entry, cwd)
		if err != nil {
			return nil, fmt.Errorf("sandbox_dirs %q: %w", entry, err)
		}
		dirs = append(dirs, matches...)
	}

	slices.Sort(dirs)
	return slices.Compact(dirs), nil
}

// matchSandboxDirs returns the dirs in cwd that entry matches; an unusable one is an error, or skipped if a glob found it.
func matchSandboxDirs(entry, cwd string) ([]string, error) {
	slashed := filepath.ToSlash(entry)
	pattern := path.Clean(slashed)
	candidates, err := findSandboxDirs(pattern, cwd)
	if err != nil {
		return nil, err
	}

	isGlob := strings.ContainsAny(pattern, `*?[`)
	var dirs []string
	for _, dir := range candidates {
		err := checkSandboxDir(dir, cwd)
		if err != nil && !isGlob {
			return nil, err
		}
		if err != nil {
			logging.Warnf("sandbox_dirs %q: skipped, the sandbox uses the host's copy: %v", entry, err)
			continue
		}
		dirs = append(dirs, dir)
	}
	return dirs, nil
}

// findSandboxDirs returns the dirs in cwd that pattern matches; only their parent has to exist.
func findSandboxDirs(pattern, cwd string) ([]string, error) {
	name := path.Base(pattern)
	workspace := os.DirFS(cwd)
	parents, err := fs.Glob(workspace, path.Dir(pattern))
	if err != nil {
		return nil, err
	}

	var dirs []string
	for _, parent := range parents {
		if holdsSandboxDir(workspace, parent, name) {
			dirs = append(dirs, path.Join(parent, name))
		}
	}
	return dirs, nil
}

// holdsSandboxDir reports whether parent is a dir that can hold name; for node_modules, a Node package.
func holdsSandboxDir(workspace fs.FS, parent, name string) bool {
	info, err := fs.Stat(workspace, parent)
	if err != nil || !info.IsDir() {
		return false
	}
	if name != nodeModulesDir {
		return true
	}

	manifest := path.Join(parent, "package.json")
	_, err = fs.Stat(workspace, manifest)
	return err == nil
}

// checkSandboxDir refuses a dir with a colon or through a symlink.
func checkSandboxDir(dir, cwd string) error {
	if strings.Contains(dir, ":") {
		return fmt.Errorf("%s: a path can't contain a colon", dir)
	}

	host := filepath.Join(cwd, dir)
	if link, ok := workspaceSymlink(host, cwd); ok {
		return fmt.Errorf("%s goes through workspace symlink %s", dir, link)
	}
	return nil
}

// sandboxVolumeName names the volume for dir in cwd, with a hash so projects never share one.
func sandboxVolumeName(cwd, dir string) string {
	project := resolveExisting(cwd)
	if caseInsensitivePaths {
		project = strings.ToLower(project)
	}

	key := project + "\x00" + dir
	sum := sha256.Sum256([]byte(key))
	hash := hex.EncodeToString(sum[:4])

	label := filepath.Base(project) + "-" + dir
	safe := unsafeVolumeChars.ReplaceAllString(label, "-")
	// Docker refuses a name starting with a dot or dash
	return strings.TrimLeft(safe+"-"+hash, ".-")
}
