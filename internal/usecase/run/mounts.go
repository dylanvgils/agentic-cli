package run

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/config/agentichome"
	"github.com/dylanvgils/agentic-cli/internal/infra/secretstore"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// goosDarwin is runtime.GOOS on macOS.
const goosDarwin = "darwin"

// caseInsensitivePaths reports whether host paths differing only in case name the same file, as on default macOS and Windows filesystems.
const caseInsensitivePaths = runtime.GOOS == goosDarwin || runtime.GOOS == "windows"

// macDataVolume is where macOS also shows the files of /Users and other writable dirs.
const macDataVolume = "/System/Volumes/Data"

// mountSet is the tool container's mounts, plus the tool home holding the config they must not expose.
type mountSet struct {
	mounts   []sandbox.Mount
	toolHome string
}

// newMountSet parses the run's mounts and checks them, so an unchecked set never reaches a runtime.
func newMountSet(c runConfig, files runFiles, marketplaceMounts []string) (mountSet, error) {
	mounts, err := runMountList(c, files, marketplaceMounts)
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

// checkMounts refuses mounts that can't be resolved or expose what the tool must not reach.
func (m mountSet) checkMounts() error {
	if err := m.checkResolvable(); err != nil {
		return err
	}
	if err := m.checkSymlinks(); err != nil {
		return err
	}
	if err := m.checkSandboxDirs(); err != nil {
		return err
	}
	if err := m.checkHostPaths(); err != nil {
		return err
	}
	return m.checkConfigNotMounted()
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

// checkSandboxDirs refuses sandbox dirs that became unusable, e.g. swapped for a symlink.
func (m mountSet) checkSandboxDirs() error {
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}

	for _, mount := range m.mounts {
		if !isSandboxDir(mount, cwd) {
			continue
		}
		if err := checkSandboxDir(workspaceDir(mount), cwd); err != nil {
			return fmt.Errorf("sandbox dir %w", err)
		}
	}
	return nil
}

// checkHostPaths refuses a risky workspace and risky user mounts.
func (m mountSet) checkHostPaths() error {
	for _, mount := range m.mounts {
		if mount.Named {
			continue
		}

		if path.Clean(mount.Target) == sandbox.WorkspaceContainerPath {
			if err := checkWorkspace(mount.Source, m.toolHome); err != nil {
				return err
			}
		}

		if !mount.User {
			continue
		}
		if err := checkUserMount(mount.Source, m.toolHome); err != nil {
			return err
		}
	}
	return nil
}

// checkConfigNotMounted refuses any mount containing or inside agentic.json, state.json or the secret store, so the agent
// can't change machine-wide settings, trust dirs, approve settings itself or read file-backed secrets. The $PWD workspace
// mount makes this refuse a cwd inside them too.
func (m mountSet) checkConfigNotMounted() error {
	protected := []string{
		agentichome.ConfigFile(m.toolHome),
		agentichome.StateFile(m.toolHome),
		secretstore.Dir(m.toolHome),
	}
	for _, path := range protected {
		for _, root := range m.hostPaths() {
			if within(path, root) || within(root, path) {
				return fmt.Errorf("mount %s would expose %s to the tool container; mount a path that doesn't overlap it", root, path)
			}
		}
	}
	return nil
}

// runMountList lists the tool's mounts: its own, flag and config mounts, sandbox dirs, marketplaces, instructions, then the CA bundle.
func runMountList(c runConfig, files runFiles, marketplaceMounts []string) ([]sandbox.Mount, error) {
	own := slices.Concat(c.Mounts.Base, c.Mounts.SandboxDirs)
	markStateFiles(c, own)

	marketplaces, err := parseMountSpecs(c, marketplaceMounts)
	if err != nil {
		return nil, err
	}

	generated, err := runFileMounts(c, files)
	if err != nil {
		return nil, err
	}

	return slices.Concat(own, marketplaces, generated), nil
}

// markStateFiles marks the mounts of the tool's state files as files.
func markStateFiles(c runConfig, mounts []sandbox.Mount) {
	stateFiles := stateFilePaths(c.Tool, c.Homes.Tool)
	for i, m := range mounts {
		mounts[i].File = slices.Contains(stateFiles, m.Source)
	}
}

// runFileMounts returns the mounts of the run's own files, marked as files.
func runFileMounts(c runConfig, files runFiles) ([]sandbox.Mount, error) {
	specs := []string{
		files.Instructions,
		files.CABundle,
	}
	mounts, err := parseMountSpecs(c, specs)
	if err != nil {
		return nil, err
	}

	for i := range mounts {
		mounts[i].File = true
	}

	return mounts, nil
}

// parseMountSpecs parses specs, skipping empty ones.
func parseMountSpecs(c runConfig, specs []string) ([]sandbox.Mount, error) {
	var mounts []sandbox.Mount
	for _, spec := range specs {
		if spec == "" {
			continue
		}

		m, err := sandbox.ParseMount(spec, c.Homes.Tool, c.Homes.Container)
		if err != nil {
			return nil, err
		}

		mounts = append(mounts, m)
	}

	return mounts, nil
}

// recheckMounts runs the mount checks on rs's mounts again.
func recheckMounts(rs sandbox.RunSpec) error {
	m := mountSet{mounts: rs.Mounts, toolHome: rs.ToolHome}
	if err := m.checkMounts(); err != nil {
		return fmt.Errorf("mounts changed after the run was checked: %w", err)
	}
	return nil
}

// hasTarget reports whether one of mounts is at target.
func hasTarget(mounts []sandbox.Mount, target string) bool {
	return slices.ContainsFunc(mounts, func(m sandbox.Mount) bool { return path.Clean(m.Target) == target })
}

// overlapping returns the mount, besides the workspace, around or inside m: a link in the outer could redirect the inner.
func overlapping(m sandbox.Mount, used []sandbox.Mount) (sandbox.Mount, bool) {
	for _, other := range used {
		target := path.Clean(other.Target)
		if target == sandbox.WorkspaceContainerPath {
			continue
		}
		if strings.HasPrefix(m.Target, target+"/") || strings.HasPrefix(target, m.Target+"/") {
			return other, true
		}
	}
	return sandbox.Mount{}, false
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

	if runtime.GOOS == goosDarwin {
		for i, form := range forms {
			forms[i] = trimDataVolume(form)
		}
	}

	if ignoreCase {
		for i, form := range forms {
			forms[i] = strings.ToLower(form)
		}
	}
	return forms
}

// trimDataVolume returns path without macOS's data volume prefix.
func trimDataVolume(path string) string {
	rest, ok := strings.CutPrefix(path, macDataVolume)
	if !ok || (rest != "" && rest[0] != '/') {
		return path
	}
	return "/" + strings.TrimPrefix(rest, "/")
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
