package agenticrc

import (
	"errors"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/infra/urlmatch"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// containerHomePrefix starts every container path a Tool sets.
const containerHomePrefix = "$CONTAINER_HOME/"

// reservedNamePrefix starts the names that would clash with agentic's base images.
const reservedNamePrefix = "base"

var (
	// reservedToolNames would clash with agentic's own images (agentic-proxy) or runtime layers (agentic-version-node).
	reservedToolNames = []string{
		"aqua",
		"debian",
		"dind",
		"docker",
		"dockerd",
		"dotnet",
		"go",
		"java",
		"node",
		"proxy",
	}

	// debianNames are the users and groups in debian:13-slim that fit validToolName; the build can't create them again.
	debianNames = strings.Fields(`
		adm audio backup bin cdrom daemon dialout dip disk fax floppy games
		irc kmem list lp mail man news nobody nogroup operator plugdev root
		sasl shadow src staff sudo sync sys tape tty users utmp uucp
		video voice
	`)

	// validToolName fits image and Linux user names; no '-', so image names stay unambiguous.
	validToolName = regexp.MustCompile(`^[a-z][a-z0-9]{0,31}$`)

	// validInstallURL has no shell metacharacters, as the build passes it to curl unquoted.
	validInstallURL = regexp.MustCompile(`^https://[A-Za-z0-9.-]+(:[0-9]+)?(/[A-Za-z0-9._~%+/-]*)?$`)

	// validChecksum is a hex SHA-256.
	validChecksum = regexp.MustCompile(`^[0-9a-f]{64}$`)

	// validEnvKey is a shell variable name.
	validEnvKey = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

	// validHomeDir is a clean relative path without shell metacharacters, as the build doesn't quote it.
	validHomeDir = regexp.MustCompile(`^\.{0,2}[A-Za-z0-9_-][A-Za-z0-9._-]*(/\.{0,2}[A-Za-z0-9_-][A-Za-z0-9._-]*)*$`)

	// validStateName is a single path segment under the tool's state dir.
	validStateName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)
)

// ToolState is a container dir kept across runs in the tool's state dir under Name.
type ToolState struct {
	Name string `toml:"name,omitempty" json:"name"`
	Path string `toml:"path,omitempty" json:"path"`
}

// ToolInstall is how a Tool is installed into its image.
type ToolInstall struct {
	// URL is the vendor install script, checked against Checksum before it runs
	URL      string   `toml:"url,omitempty" json:"url"`
	Checksum string   `toml:"checksum,omitempty" json:"checksum"`
	Args     []string `toml:"args,omitempty" json:"args,omitempty"`
	// After are shell commands run after the script
	After []string `toml:"after,omitempty" json:"after,omitempty"`
	// PathDirs are dirs in the tool user's home put on PATH before the script runs
	PathDirs []string `toml:"path_dirs,omitempty" json:"path_dirs,omitempty"`
	// AsUser runs the script as the tool user instead of root
	AsUser         bool   `toml:"as_user,omitempty" json:"as_user,omitempty"`
	VersionCommand string `toml:"version_command,omitempty" json:"version_command"`
}

// ToolBuild is what a Tool's image gets besides the install.
type ToolBuild struct {
	Bases       []string          `toml:"bases,omitempty" json:"bases,omitempty"`
	AptPackages []string          `toml:"apt_packages,omitempty" json:"apt_packages,omitempty"`
	HomeDirs    []string          `toml:"home_dirs,omitempty" json:"home_dirs,omitempty"`
	Env         map[string]string `toml:"env,omitempty" json:"env,omitempty"`
}

// ToolRun is what a run of a Tool gets.
type ToolRun struct {
	AllowedHosts      []string    `toml:"allowed_hosts,omitempty" json:"allowed_hosts,omitempty"`
	CredentialPresets []string    `toml:"credential_presets,omitempty" json:"credential_presets,omitempty"`
	State             []ToolState `toml:"state,omitempty" json:"state,omitempty"`
	// Instructions is the global instructions file's container path, inside one of State's paths
	Instructions string `toml:"instructions,omitempty" json:"instructions,omitempty"`
}

// Tool is a coding tool defined in a tool file instead of shipped with agentic.
type Tool struct {
	// Name is the tool file's name, never a key in it
	Name    string      `toml:"name,omitempty" json:"name"`
	Install ToolInstall `toml:"install,omitempty" json:"install"`
	Build   ToolBuild   `toml:"build,omitempty" json:"build,omitzero"`
	Run     ToolRun     `toml:"run,omitempty" json:"run,omitzero"`
}

// Validate returns an error naming t if any of its fields is invalid.
func (t Tool) Validate() error {
	if err := CheckToolName(t.Name); err != nil {
		return err
	}

	errs := []error{
		t.validatePrintable(),
		validateInstallURL(t.Install.URL),
		validateChecksum(t.Install.Checksum),
		validateVersionCommand(t.Install.VersionCommand),
		validateHomeDirs("install.path_dirs", t.Install.PathDirs),
		validateHomeDirs("build.home_dirs", t.Build.HomeDirs),
		validateEnvKeys(t.Build.Env),
		validateAllowedHosts(t.Run.AllowedHosts),
		validateCredentialPresets(t.Run.CredentialPresets),
		validateState(t.Run.State),
		t.validateInstructions(),
	}
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("tool %q: %w", t.Name, err)
	}
	return nil
}

// InstructionsState returns the State entry holding t's instructions file and the file's path inside it.
func (t Tool) InstructionsState() (state ToolState, rel string, ok bool) {
	run := t.Run
	for _, s := range run.State {
		if after, found := strings.CutPrefix(run.Instructions, s.Path+"/"); found {
			return s, after, true
		}
	}
	return ToolState{}, "", false
}

// validatePrintable refuses control characters: a newline could inject Dockerfile lines.
func (t Tool) validatePrintable() error {
	for _, value := range t.textValues() {
		if !isPrintable(value) {
			return fmt.Errorf("value %q has unprintable characters", value)
		}
	}
	return nil
}

// textValues returns t's strings, except the name and install URL, which have strict patterns.
func (t Tool) textValues() []string {
	install := t.Install
	build := t.Build
	run := t.Run
	envKeys := maps.Keys(build.Env)
	envValues := maps.Values(build.Env)

	values := []string{install.Checksum, install.VersionCommand, run.Instructions}
	values = append(values, install.Args...)
	values = append(values, install.After...)
	values = append(values, install.PathDirs...)
	values = append(values, build.Bases...)
	values = append(values, build.AptPackages...)
	values = append(values, build.HomeDirs...)
	values = append(values, run.AllowedHosts...)
	values = append(values, run.CredentialPresets...)
	values = slices.AppendSeq(values, envKeys)
	values = slices.AppendSeq(values, envValues)
	for _, state := range run.State {
		values = append(values, state.Name, state.Path)
	}
	return values
}

// validateInstructions requires a path inside a state path, if set.
func (t Tool) validateInstructions() error {
	instructions := t.Run.Instructions
	if instructions == "" {
		return nil
	}
	_, _, inState := t.InstructionsState()
	if !inState || !isContainerHomePath(instructions) {
		return fmt.Errorf("run.instructions %q must be a clean path inside one of the run.state paths", instructions)
	}
	return nil
}

// CheckToolName returns an error if name can't name a defined tool.
func CheckToolName(name string) error {
	if !validToolName.MatchString(name) {
		return fmt.Errorf("invalid tool name %q: use a lowercase letter, then up to 31 lowercase letters or digits", name)
	}
	if strings.HasPrefix(name, reservedNamePrefix) || slices.Contains(reservedToolNames, name) {
		return fmt.Errorf("tool name %q is reserved by agentic", name)
	}
	if slices.Contains(debianNames, name) {
		return fmt.Errorf("tool name %q is reserved by Debian", name)
	}
	return nil
}

// duplicateTool returns the first tool name that appears twice.
func duplicateTool(tools []Tool) (string, bool) {
	seen := make(map[string]bool, len(tools))
	for _, t := range tools {
		if seen[t.Name] {
			return t.Name, true
		}
		seen[t.Name] = true
	}
	return "", false
}

// validateInstallURL requires a plain https URL.
func validateInstallURL(raw string) error {
	if !validInstallURL.MatchString(raw) {
		return fmt.Errorf("install.url %q must be an https URL without query or special characters", raw)
	}
	return nil
}

// validateChecksum requires a hex SHA-256.
func validateChecksum(checksum string) error {
	if !validChecksum.MatchString(checksum) {
		return errors.New("install.checksum must be the script's SHA-256 in lowercase hex")
	}
	return nil
}

// validateVersionCommand requires a command.
func validateVersionCommand(command string) error {
	if strings.TrimSpace(command) == "" {
		return errors.New("install.version_command must not be empty")
	}
	return nil
}

// validateHomeDirs requires plain relative paths in key.
func validateHomeDirs(key string, dirs []string) error {
	for _, dir := range dirs {
		if !validHomeDir.MatchString(dir) {
			return fmt.Errorf("%s entry %q must be a clean relative path without special characters", key, dir)
		}
	}
	return nil
}

// validateEnvKeys requires shell variable names that agentic doesn't manage.
func validateEnvKeys(env map[string]string) error {
	for key := range env {
		if !validEnvKey.MatchString(key) {
			return fmt.Errorf("build.env key %q is not a valid variable name", key)
		}
		// With proxy and dind on, as the image is used with either
		if sandbox.IsReservedEnvName(key, true, true) {
			return fmt.Errorf("build.env key %q is managed by agentic and cannot be set", key)
		}
	}
	return nil
}

// validateAllowedHosts requires entries the proxy can match.
func validateAllowedHosts(hosts []string) error {
	for _, host := range hosts {
		if !urlmatch.ValidHostEntry(host) {
			return fmt.Errorf("run.allowed_hosts entry %q must be a hostname, an IP, .example.com or *.example.com", host)
		}
	}
	return nil
}

// validateCredentialPresets requires CredentialPresets.
func validateCredentialPresets(presets []string) error {
	for _, preset := range presets {
		if !slices.Contains(CredentialPresets, preset) {
			valid := strings.Join(CredentialPresets, ", ")
			return fmt.Errorf("unknown run.credential_presets entry %q (valid: %s)", preset, valid)
		}
	}
	return nil
}

// validateState requires unique, safe names and unique, clean paths under the container home.
func validateState(states []ToolState) error {
	seen := make(map[string]bool, len(states))
	seenPaths := make(map[string]bool, len(states))
	for _, s := range states {
		if !validStateName.MatchString(s.Name) {
			return fmt.Errorf("run.state name %q must match %s", s.Name, validStateName.String())
		}
		if seen[s.Name] {
			return fmt.Errorf("run.state name %q is used twice", s.Name)
		}
		seen[s.Name] = true
		if !isContainerHomePath(s.Path) {
			return fmt.Errorf("run.state %q: path %q must be a clean path under %s without ':' or '\\'", s.Name, s.Path, containerHomePrefix)
		}
		if seenPaths[s.Path] {
			return fmt.Errorf("run.state path %q is used twice", s.Path)
		}
		seenPaths[s.Path] = true
	}
	return nil
}

// isContainerHomePath reports whether p is a clean path below the container home, without ':' (mount options) or '\' (a separator on Windows).
func isContainerHomePath(p string) bool {
	rel, found := strings.CutPrefix(p, containerHomePrefix)
	if !found || rel == "" || strings.ContainsAny(rel, `:\`) {
		return false
	}
	escapes := rel == ".." || strings.HasPrefix(rel, "../")
	return path.Clean(rel) == rel && !path.IsAbs(rel) && !escapes
}
