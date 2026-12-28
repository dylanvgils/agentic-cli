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
	"unicode"

	"github.com/dylanvgils/agentic-cli/internal/infra/hostfs"
	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// nodeModulesDir is only mounted next to a package.json.
const nodeModulesDir = "node_modules"

// maxVolumeLabel caps the readable part of a volume name.
const maxVolumeLabel = 64

// unsafeVolumeChars matches characters a volume name can't have.
var unsafeVolumeChars = regexp.MustCompile(`[^a-zA-Z0-9_.-]`)

// sandboxDirMounts returns a volume for each dir entries match that taken doesn't mount.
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

// onDisks returns mounts with each volume on a disk of its own.
func onDisks(mounts []sandbox.Mount) []sandbox.Mount {
	disks := slices.Clone(mounts)
	for i := range disks {
		disks[i].Disk = true
	}

	return disks
}

// createMountpoints creates the missing host dirs, which Docker would create as root.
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

// globsLast moves globs last, so their matches never block a named dir.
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

// matchSandboxDirs returns the volumes for entry; an unusable dir is an error, or skipped for a glob.
func matchSandboxDirs(entry, cwd string, used []sandbox.Mount) ([]sandbox.Mount, error) {
	dirs, err := findSandboxDirs(entry, cwd)
	if err != nil {
		return nil, err
	}

	var mounts []sandbox.Mount
	for _, dir := range dirs {
		m := sandboxDirMount(cwd, dir)
		if hasTarget(used, m.Target) {
			continue
		}

		err := checkSandboxMount(m, cwd, used)
		if err != nil && !isGlob(entry) {
			return nil, err
		}
		if err != nil {
			logging.Warnf("sandbox_dirs %q: skipped: %v", entry, err)
			continue
		}
		mounts = append(mounts, m)
	}
	return mounts, nil
}

// isGlob reports whether entry has a glob.
func isGlob(entry string) bool {
	return strings.ContainsAny(entry, `*?[`)
}

// findSandboxDirs returns the dirs entry matches; only their parent has to exist.
func findSandboxDirs(entry, cwd string) ([]string, error) {
	slashed := filepath.ToSlash(entry)
	pattern := path.Clean(slashed)
	name := path.Base(pattern)
	above := path.Dir(pattern)
	workspace := os.DirFS(cwd)
	parents, err := fs.Glob(workspace, above)
	if err != nil {
		return nil, err
	}

	var dirs []string
	for _, parent := range parents {
		if !globMatchesSkipped(above, parent) && holdsSandboxDir(workspace, parent, name) {
			dirs = append(dirs, path.Join(parent, name))
		}
	}
	return dirs, nil
}

// globMatchesSkipped reports whether a glob in pattern matched a dir globs skip.
func globMatchesSkipped(pattern, dir string) bool {
	globs := strings.Split(pattern, "/")
	for i, name := range strings.Split(dir, "/") {
		if isGlob(globs[i]) && isSkippedByGlob(globs[i], name) {
			return true
		}
	}
	return false
}

// isSkippedByGlob reports whether name is node_modules, or hidden while glob doesn't start with a dot.
func isSkippedByGlob(glob, name string) bool {
	hidden := strings.HasPrefix(name, ".") && !strings.HasPrefix(glob, ".")
	return hidden || name == nodeModulesDir
}

// holdsSandboxDir reports whether parent is a dir, and a Node package if name is node_modules.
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

// checkSandboxMount refuses an unusable dir or one overlapping used.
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

// checkSandboxDir refuses a dir with a colon or unprintable character, through a symlink or that is a file.
func checkSandboxDir(dir, cwd string) error {
	if strings.Contains(dir, ":") {
		return fmt.Errorf("%s: a path can't contain a colon", dir)
	}
	// It ends up in the agent's instructions
	if strings.ContainsFunc(dir, isUnprintable) {
		return fmt.Errorf("%q: a path can't contain unprintable characters", dir)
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

// isUnprintable reports whether r is a control or other invisible character, e.g. a newline.
func isUnprintable(r rune) bool {
	return !unicode.IsPrint(r)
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
	text := filepath.Base(project) + "-" + dir
	label := unsafeVolumeChars.ReplaceAllString(text, "-")
	label = label[:min(len(label), maxVolumeLabel)]
	name := label + "-" + sandboxDirHash(project, dir)
	// Docker refuses a name starting with one of these
	return strings.TrimLeft(name, "._-")
}

// sandboxDirHash identifies dir in project.
func sandboxDirHash(project, dir string) string {
	key := project + "\x00" + dir
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:8])
}

// projectPath returns cwd in one form, however it was reached.
func projectPath(cwd string) string {
	resolved := resolveExisting(cwd)
	if caseInsensitivePaths {
		return strings.ToLower(resolved)
	}
	return resolved
}
