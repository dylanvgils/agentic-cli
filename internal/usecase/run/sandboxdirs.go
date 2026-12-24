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
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// nodeModulesDir is the sandbox dir only a Node package gets.
const nodeModulesDir = "node_modules"

// unsafeVolumeChars matches characters a volume name can't have.
var unsafeVolumeChars = regexp.MustCompile(`[^a-zA-Z0-9_.-]`)

// sandboxDirMounts returns a named volume for each workspace dir that entries match, over the host's copy; a dir that
// taken already mounts is left out.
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

// sandboxDirMount returns the named volume over dir in cwd.
func sandboxDirMount(cwd, dir string) sandbox.Mount {
	return sandbox.Mount{
		Source: sandboxVolumeName(cwd, dir),
		Target: path.Join(sandbox.WorkspaceContainerPath, dir),
		Named:  true,
	}
}

// createMountpoints creates the missing workspace dirs that mounts go over, which Docker would create as root.
func createMountpoints(mounts []sandbox.Mount) error {
	if len(mounts) == 0 {
		return nil
	}

	// A root, so a link planted after the check can't lead outside the workspace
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

// matchSandboxDirs returns the slash-separated dirs in cwd that entry names, existing or not, as long as their parent does.
func matchSandboxDirs(entry, cwd string) ([]string, error) {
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
		if !holdsSandboxDir(workspace, parent, name) {
			continue
		}

		dir := path.Join(parent, name)
		if err := checkSandboxDir(dir, cwd); err != nil {
			return nil, err
		}
		dirs = append(dirs, dir)
	}
	return dirs, nil
}

// holdsSandboxDir reports whether parent is a dir that name belongs in: node_modules only goes next to a package.json, so
// a shared config leaves other projects alone.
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

// checkSandboxDir refuses a dir that would change the volume spec or that goes through a symlink in cwd.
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

// sandboxVolumeName names the volume for dir in cwd, with a hash of both so no two projects share one.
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
