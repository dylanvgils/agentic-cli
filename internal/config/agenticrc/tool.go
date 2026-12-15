package agenticrc

import (
	"errors"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
)

// containerHomePrefix starts every container path a Tool sets.
const containerHomePrefix = "$CONTAINER_HOME/"

// reservedNamePrefix starts the names that would clash with agentic's base images.
const reservedNamePrefix = "base"

var (
	// reservedToolNames would clash with agentic's own images (agentic-proxy) or the container's root user.
	reservedToolNames = []string{
		"aqua",
		"dind",
		"dockerd",
		"proxy",
		"root",
	}

	// validToolName fits image and Linux user names; no '-', so image names stay unambiguous.
	validToolName = regexp.MustCompile(`^[a-z][a-z0-9]{0,31}$`)

	// validInstallURL has no shell metacharacters, as the build passes it to curl unquoted.
	validInstallURL = regexp.MustCompile(`^https://[A-Za-z0-9.-]+(:[0-9]+)?(/[A-Za-z0-9._~%+/-]*)?$`)

	// validChecksum is a hex SHA-256.
	validChecksum = regexp.MustCompile(`^[0-9a-f]{64}$`)

	// validEnvKey is a shell variable name.
	validEnvKey = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

	// validStateName is a single path segment under the tool's state dir.
	validStateName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)
)

// ToolState is a container dir kept across runs in the tool's state dir under Name.
type ToolState struct {
	Name string `toml:"name,omitempty" json:"name"`
	Path string `toml:"path,omitempty" json:"path"`
}

// Tool is a coding tool defined in config instead of shipped with agentic.
type Tool struct {
	Name string `toml:"name,omitempty" json:"name"`
	// InstallURL is the vendor install script, checked against InstallChecksum before it runs
	InstallURL      string   `toml:"install_url,omitempty" json:"install_url"`
	InstallChecksum string   `toml:"install_checksum,omitempty" json:"install_checksum"`
	InstallArgs     []string `toml:"install_args,omitempty" json:"install_args,omitempty"`
	// InstallAfter are shell commands run after the script
	InstallAfter []string `toml:"install_after,omitempty" json:"install_after,omitempty"`
	// InstallAsUser runs the script as the tool user instead of root
	InstallAsUser     bool              `toml:"install_as_user,omitempty" json:"install_as_user,omitempty"`
	VersionCommand    string            `toml:"version_command,omitempty" json:"version_command"`
	Bases             []string          `toml:"bases,omitempty" json:"bases,omitempty"`
	AptPackages       []string          `toml:"apt_packages,omitempty" json:"apt_packages,omitempty"`
	HomeDirs          []string          `toml:"home_dirs,omitempty" json:"home_dirs,omitempty"`
	Env               map[string]string `toml:"env,omitempty" json:"env,omitempty"`
	AllowedHosts      []string          `toml:"allowed_hosts,omitempty" json:"allowed_hosts,omitempty"`
	CredentialPresets []string          `toml:"credential_presets,omitempty" json:"credential_presets,omitempty"`
	State             []ToolState       `toml:"state,omitempty" json:"state,omitempty"`
	// Instructions is the global instructions file's container path, inside one of State's paths
	Instructions string `toml:"instructions,omitempty" json:"instructions,omitempty"`
}

// Validate returns an error naming t if any of its fields is invalid.
func (t Tool) Validate() error {
	if err := CheckToolName(t.Name); err != nil {
		return err
	}

	errs := []error{
		t.validatePrintable(),
		validateInstallURL(t.InstallURL),
		validateChecksum(t.InstallChecksum),
		validateVersionCommand(t.VersionCommand),
		validateEnvKeys(t.Env),
		validateState(t.State),
		t.validateInstructions(),
	}
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("tool %q: %w", t.Name, err)
	}
	return nil
}

// InstructionsState returns the State entry holding t's instructions file and the file's path inside it.
func (t Tool) InstructionsState() (state ToolState, rel string, ok bool) {
	for _, s := range t.State {
		if after, found := strings.CutPrefix(t.Instructions, s.Path+"/"); found {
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
	envKeys := maps.Keys(t.Env)
	envValues := maps.Values(t.Env)

	values := []string{t.InstallChecksum, t.VersionCommand, t.Instructions}
	values = append(values, t.InstallArgs...)
	values = append(values, t.InstallAfter...)
	values = append(values, t.Bases...)
	values = append(values, t.AptPackages...)
	values = append(values, t.HomeDirs...)
	values = append(values, t.AllowedHosts...)
	values = append(values, t.CredentialPresets...)
	values = slices.AppendSeq(values, envKeys)
	values = slices.AppendSeq(values, envValues)
	for _, state := range t.State {
		values = append(values, state.Name, state.Path)
	}
	return values
}

// validateInstructions requires a path inside a state path, if set.
func (t Tool) validateInstructions() error {
	if t.Instructions == "" {
		return nil
	}
	_, _, inState := t.InstructionsState()
	if !inState || !isContainerHomePath(t.Instructions) {
		return fmt.Errorf("instructions %q must be a clean path inside one of the state paths", t.Instructions)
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
	return nil
}

// validateInstallURL requires a plain https URL.
func validateInstallURL(raw string) error {
	if !validInstallURL.MatchString(raw) {
		return fmt.Errorf("install_url %q must be an https URL without query or special characters", raw)
	}
	return nil
}

// validateChecksum requires a hex SHA-256.
func validateChecksum(checksum string) error {
	if !validChecksum.MatchString(checksum) {
		return errors.New("install_checksum must be the script's SHA-256 in lowercase hex")
	}
	return nil
}

// validateVersionCommand requires a command, which also checks the install worked.
func validateVersionCommand(command string) error {
	if strings.TrimSpace(command) == "" {
		return errors.New("version_command must not be empty")
	}
	return nil
}

// validateEnvKeys requires shell variable names.
func validateEnvKeys(env map[string]string) error {
	for key := range env {
		if !validEnvKey.MatchString(key) {
			return fmt.Errorf("env key %q is not a valid variable name", key)
		}
	}
	return nil
}

// validateState requires unique, safe names and clean paths under the container home.
func validateState(states []ToolState) error {
	seen := make(map[string]bool, len(states))
	for _, s := range states {
		if !validStateName.MatchString(s.Name) {
			return fmt.Errorf("state name %q must match %s", s.Name, validStateName.String())
		}
		if seen[s.Name] {
			return fmt.Errorf("state name %q is used twice", s.Name)
		}
		seen[s.Name] = true
		if !isContainerHomePath(s.Path) {
			return fmt.Errorf("state %q: path %q must be a clean path under %s without ':'", s.Name, s.Path, containerHomePrefix)
		}
	}
	return nil
}

// isContainerHomePath reports whether p is a clean path below the container home, without the ':' that starts mount options.
func isContainerHomePath(p string) bool {
	rel, found := strings.CutPrefix(p, containerHomePrefix)
	if !found || rel == "" || strings.Contains(rel, ":") {
		return false
	}
	escapes := rel == ".." || strings.HasPrefix(rel, "../")
	return path.Clean(rel) == rel && !path.IsAbs(rel) && !escapes
}
