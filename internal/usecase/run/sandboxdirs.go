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

	var mounts []sandbox.Mount
	for _, entry := range globsLast(entries) {
		used := slices.Concat(taken, mounts)
		matched, err := matchSandboxDirs(entry, cwd, used)
		if err != nil {
			return nil, fmt.Errorf("sandbox_dirs %q: %w", entry, err)
		}
		mounts = append(mounts, matched...)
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
		dir := workspaceDir(m)
		if err := root.MkdirAll(dir, hostfs.Shared.Dir()); err != nil {
			return fmt.Errorf("create sandbox dir: %w", err)
		}
	}
	return nil
}

// globsLast returns entries with the globs last, so a glob match never blocks a dir listed by name.
func globsLast(entries []string) []string {
	var named, globs []string
	for _, entry := range entries {
		if isGlob(entry) {
			globs = append(globs, entry)
		} else {
			named = append(named, entry)
		}
	}
	return append(named, globs...)
}

// matchSandboxDirs returns a volume for each dir in cwd that entry matches and used doesn't mount; an unusable one is an
// error, or skipped if a glob found it.
func matchSandboxDirs(entry, cwd string, used []sandbox.Mount) ([]sandbox.Mount, error) {
	mounts, err := unmountedSandboxDirs(entry, cwd, used)
	if err != nil {
		return nil, err
	}

	if isGlob(entry) {
		return usableSandboxMounts(entry, cwd, mounts, used), nil
	}
	for _, m := range mounts {
		if err := checkSandboxMount(m, cwd, used); err != nil {
			return nil, err
		}
	}
	return mounts, nil
}

// unmountedSandboxDirs returns a volume for each dir in cwd that entry matches and used doesn't mount, unchecked.
func unmountedSandboxDirs(entry, cwd string, used []sandbox.Mount) ([]sandbox.Mount, error) {
	dirs, err := findSandboxDirs(entry, cwd)
	if err != nil {
		return nil, err
	}

	var mounts []sandbox.Mount
	for _, dir := range dirs {
		m := sandboxDirMount(cwd, dir)
		if !hasTarget(used, m.Target) {
			mounts = append(mounts, m)
		}
	}
	return mounts, nil
}

// usableSandboxMounts returns the mounts that pass the checks, warning about the others.
func usableSandboxMounts(entry, cwd string, mounts, used []sandbox.Mount) []sandbox.Mount {
	var usable []sandbox.Mount
	for _, m := range mounts {
		if err := checkSandboxMount(m, cwd, used); err != nil {
			logging.Warnf("sandbox_dirs %q: skipped, the sandbox uses the host's copy: %v", entry, err)
			continue
		}
		usable = append(usable, m)
	}
	return usable
}

// isGlob reports whether entry has a glob.
func isGlob(entry string) bool {
	return strings.ContainsAny(entry, `*?[`)
}

// findSandboxDirs returns the dirs in cwd that entry matches; only their parent has to exist.
func findSandboxDirs(entry, cwd string) ([]string, error) {
	slashed := filepath.ToSlash(entry)
	pattern := path.Clean(slashed)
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

// checkSandboxMount refuses a sandbox dir m that can't be mounted in cwd next to used.
func checkSandboxMount(m sandbox.Mount, cwd string, used []sandbox.Mount) error {
	dir := workspaceDir(m)
	if err := checkSandboxDir(dir, cwd); err != nil {
		return err
	}
	if other, ok := overlapping(m, used); ok {
		return fmt.Errorf("%s overlaps the mount at %s", dir, other.Target)
	}
	return nil
}

// checkSandboxDir refuses a dir with a colon, through a symlink or that is a file.
func checkSandboxDir(dir, cwd string) error {
	if strings.Contains(dir, ":") {
		return fmt.Errorf("%s: a path can't contain a colon", dir)
	}

	host := filepath.Join(cwd, dir)
	if link, ok := workspaceSymlink(host, cwd); ok {
		return fmt.Errorf("%s goes through workspace symlink %s", dir, link)
	}
	if info, err := os.Lstat(host); err == nil && !info.IsDir() {
		return fmt.Errorf("%s is not a directory", dir)
	}
	return nil
}

// workspaceDir returns m's target relative to the workspace.
func workspaceDir(m sandbox.Mount) string {
	return strings.TrimPrefix(m.Target, sandbox.WorkspaceContainerPath+"/")
}

// isSandboxDir reports whether m is the volume of a sandbox dir in cwd.
func isSandboxDir(m sandbox.Mount, cwd string) bool {
	return m.Named && m.Source == sandboxVolumeName(cwd, workspaceDir(m))
}

// sandboxVolumeName names the volume for dir in cwd, with a hash so projects never share one.
func sandboxVolumeName(cwd, dir string) string {
	project := projectPath(cwd)
	label := filepath.Base(project) + "-" + dir
	safe := unsafeVolumeChars.ReplaceAllString(label, "-")
	name := safe + "-" + sandboxDirHash(project, dir)
	// Docker refuses a name starting with one of these
	return strings.TrimLeft(name, "._-")
}

// sandboxDirHash identifies dir in project.
func sandboxDirHash(project, dir string) string {
	key := project + "\x00" + dir
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:16])
}

// projectPath returns cwd in one form, however it was reached.
func projectPath(cwd string) string {
	resolved := resolveExisting(cwd)
	if caseInsensitivePaths {
		return strings.ToLower(resolved)
	}
	return resolved
}
