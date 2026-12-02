package run

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/config/agentichome"
	"github.com/dylanvgils/agentic-cli/internal/infra/secretstore"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// caseInsensitivePaths reports whether host paths differing only in case name the same file, as on default macOS and Windows filesystems.
const caseInsensitivePaths = runtime.GOOS == "darwin" || runtime.GOOS == "windows"

// mountSet is the tool container's mounts, plus the tool home holding the config they must not expose.
type mountSet struct {
	mounts   []sandbox.Mount
	toolHome string
}

// newMountSet parses the run's mounts and checks them, so an unchecked set never reaches a runtime.
func newMountSet(c runConfig, marketplaceMounts []string) (mountSet, error) {
	mounts, err := runMountList(c, marketplaceMounts)
	if err != nil {
		return mountSet{}, err
	}

	m := mountSet{mounts: mounts, toolHome: c.Homes.Tool}
	if err := m.checkMounts(); err != nil {
		return mountSet{}, err
	}
	return m, nil
}

// hostPaths returns the host side of every bind mount.
func (m mountSet) hostPaths() []string {
	var paths []string
	for _, mount := range m.mounts {
		if !mount.Named {
			paths = append(paths, mount.Source)
		}
	}
	return paths
}

// checkMounts refuses unresolvable mounts, mounts through a workspace symlink and mounts exposing agentic.json, state.json
// or the secret store.
func (m mountSet) checkMounts() error {
	if err := m.checkResolvable(); err != nil {
		return err
	}
	if err := m.checkSymlinks(); err != nil {
		return err
	}
	if err := m.checkConfigNotMounted(); err != nil {
		return err
	}
	return m.checkSecretsNotMounted()
}

// checkResolvable refuses host paths agentic can't fully resolve or that lead into /proc, since the daemon may follow links there the other checks can't see, e.g. /proc/1/root.
func (m mountSet) checkResolvable() error {
	for _, host := range m.hostPaths() {
		abs, err := filepath.Abs(host)
		if err != nil {
			return err
		}

		if isProcPath(abs) {
			return fmt.Errorf("mount %s goes through /proc; mount the real path instead", host)
		}

		resolved, err := resolvePrefix(abs)
		if err != nil {
			return fmt.Errorf("mount %s can't be resolved: %w", host, err)
		}
		if isProcPath(resolved) {
			return fmt.Errorf("mount %s goes through /proc; mount the real path instead", host)
		}
	}
	return nil
}

// checkSymlinks refuses host paths through a symlink inside cwd, since docker follows it on the host, e.g. a planted .git -> ~/.ssh.
func (m mountSet) checkSymlinks() error {
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}

	for _, host := range m.hostPaths() {
		if link, ok := workspaceSymlink(host, cwd); ok {
			return fmt.Errorf("mount %s goes through workspace symlink %s; mount the real path instead", host, link)
		}
	}
	return nil
}

// checkConfigNotMounted refuses any mount exposing agentic.json or state.json, so the agent can't change machine-wide settings, trust dirs or approve settings itself.
func (m mountSet) checkConfigNotMounted() error {
	for _, file := range []string{agentichome.ConfigFile(m.toolHome), agentichome.StateFile(m.toolHome)} {
		if root, ok := findRoot(file, m.hostPaths()); ok {
			return fmt.Errorf("mount %s would expose %s to the tool container; mount a narrower path", root, file)
		}
	}
	return nil
}

// checkSecretsNotMounted refuses a mount containing or inside the secret store, and a cwd inside it, so the agent can't
// read file-backed secrets or change the index.
func (m mountSet) checkSecretsNotMounted() error {
	store := secretstore.Dir(m.toolHome)
	for _, root := range m.hostPaths() {
		if within(store, root) || within(root, store) {
			return fmt.Errorf("mount %s would expose secret store %s to the tool container; mount a path outside it", root, store)
		}
	}

	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	if within(cwd, store) {
		return fmt.Errorf("current directory %s is inside secret store %s; run agentic from another directory", cwd, store)
	}
	return nil
}

// recheckMounts runs the mount checks on rs's mounts again.
func recheckMounts(rs sandbox.RunSpec) error {
	m := mountSet{mounts: rs.Mounts, toolHome: rs.ToolHome}
	if err := m.checkMounts(); err != nil {
		return fmt.Errorf("mounts changed after the run was checked: %w", err)
	}
	return nil
}

// findRoot returns the first root containing path.
func findRoot(path string, roots []string) (string, bool) {
	for _, root := range roots {
		if within(path, root) {
			return root, true
		}
	}
	return "", false
}

// within reports whether path is root or below it, as written or once symlinks are resolved.
func within(path, root string) bool {
	for _, p := range pathForms(path, caseInsensitivePaths) {
		for _, r := range pathForms(root, caseInsensitivePaths) {
			if rel, err := filepath.Rel(r, p); err == nil && isInside(rel) {
				return true
			}
		}
	}
	return false
}

// pathForms returns path made absolute and, when it differs, with symlinks resolved; lower-cased if ignoreCase.
func pathForms(path string, ignoreCase bool) []string {
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}

	forms := []string{abs}
	if resolved := resolveExisting(abs); resolved != abs {
		forms = append(forms, resolved)
	}

	if ignoreCase {
		for i, form := range forms {
			forms[i] = strings.ToLower(form)
		}
	}
	return forms
}

// workspaceSymlink returns the first symlink below cwd that host goes through, dangling ones included.
func workspaceSymlink(host, cwd string) (string, bool) {
	abs, err := filepath.Abs(host)
	if err != nil {
		return "", false
	}

	root, ok := workspaceRoot(abs, cwd, caseInsensitivePaths)
	if !ok {
		return "", false
	}

	for p := abs; p != root && p != filepath.Dir(p); p = filepath.Dir(p) {
		if info, err := os.Lstat(p); err == nil && info.Mode()&os.ModeSymlink != 0 {
			return p, true
		}
	}
	return "", false
}

// workspaceRoot returns the shallowest prefix of abs that resolves to cwd, so links below cwd stay in the part checked;
// ignoreCase matches cwd regardless of case.
func workspaceRoot(abs, cwd string, ignoreCase bool) (string, bool) {
	realCwd := resolveExisting(cwd)
	root, ok := "", false
	for p := abs; ; p = filepath.Dir(p) {
		if resolved := resolveExisting(p); resolved == realCwd || (ignoreCase && strings.EqualFold(resolved, realCwd)) {
			root, ok = p, true
		}

		if filepath.Dir(p) == p {
			return root, ok
		}
	}
}

// isInside reports whether a filepath.Rel result stays inside its base.
func isInside(rel string) bool {
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// isProcPath reports whether abs is /proc or below it.
func isProcPath(abs string) bool {
	return abs == "/proc" || strings.HasPrefix(abs, "/proc/")
}

// resolveExisting resolves symlinks in the longest existing prefix of abs, so a path not created yet still resolves; abs as is when that fails.
func resolveExisting(abs string) string {
	resolved, err := resolvePrefix(abs)
	if err != nil {
		return abs
	}
	return resolved
}

// resolvePrefix resolves symlinks in the longest existing prefix of abs, failing on any error but a missing path.
func resolvePrefix(abs string) (string, error) {
	dir, rest := abs, ""
	for {
		resolved, err := filepath.EvalSymlinks(dir)
		if err == nil {
			return filepath.Join(resolved, rest), nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			return abs, nil
		}
		rest = filepath.Join(filepath.Base(dir), rest)
		dir = parent
	}
}
