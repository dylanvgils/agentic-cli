package agenticrc

import (
	"errors"
	"fmt"
	"math"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/dylanvgils/agentic-cli/internal/infra/urlmatch"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// validRCEntryName matches safe path-segment/identifier characters, used for both marketplace and custom-install names.
var validRCEntryName = regexp.MustCompile(`^[a-zA-Z0-9._-]+$`)

// scpGitURL matches an scp-style [user@]host:path URL; the host needs two characters so a Windows drive isn't one, and
// the path can't start with ':' so ext::/fd:: transports aren't either.
var scpGitURL = regexp.MustCompile(`^([^@/\s]+@)?[^@/:\s]{2,}:[^:\s]\S*$`)

// validAquaPackage matches a pinned aqua registry package: <owner>/<name>[/<sub>...]@<version>.
var validAquaPackage = regexp.MustCompile(`^[a-zA-Z0-9._-]+(/[a-zA-Z0-9._-]+)+@[a-zA-Z0-9._+-]+$`)

// validMemory matches a docker memory size: a number with an optional b, k, m or g unit.
var validMemory = regexp.MustCompile(`^[0-9]+[bkmgBKMG]?$`)

// CheckProxyBackend refuses a proxy backend other than BackendNative and BackendAgentic.
func CheckProxyBackend(name string) error {
	if name != BackendNative && name != BackendAgentic {
		return fmt.Errorf("unknown proxy backend %q: must be %q or %q", name, BackendNative, BackendAgentic)
	}
	return nil
}

// validateRC checks one layer's values; the caller prefixes the error with the layer's path.
func validateRC(rc *Config) error {
	if err := validateRun(rc.Run); err != nil {
		return err
	}

	for _, marketplace := range rc.Marketplaces {
		if err := ValidateMarketplace(marketplace); err != nil {
			return err
		}
	}

	if err := validateAquaPackages(rc.Build.AquaPackages); err != nil {
		return err
	}

	if len(rc.Tools) > 0 {
		return errors.New("[[tools]] is not read here: define each tool in .agentic/tools/<name>.toml")
	}

	return validateCustomInstalls(rc.Build.CustomInstalls)
}

// validateRun checks the [run] table and the tables under it.
func validateRun(run Run) error {
	if run.Runtime != "" {
		if _, err := sandbox.ParseRuntime(run.Runtime); err != nil {
			return fmt.Errorf("[run] %w", err)
		}
	}

	if err := validateLimits(run.Limits); err != nil {
		return fmt.Errorf("[run] %w", err)
	}
	if _, err := sandbox.ParsePorts(run.Ports); err != nil {
		return fmt.Errorf("[run] ports: %w", err)
	}
	if err := validateSandboxDirs(run.SandboxDirs); err != nil {
		return fmt.Errorf("[run] sandbox_dirs: %w", err)
	}
	if err := validateSandboxDirsStorage(run.SandboxDirsStorage); err != nil {
		return fmt.Errorf("[run] sandbox_dirs_storage: %w", err)
	}
	if err := validateLimits(run.Dind.Limits); err != nil {
		return fmt.Errorf("[run.dind] %w", err)
	}

	return validateProxy(run.Proxy)
}

// validateSandboxDirs checks each sandbox_dirs entry.
func validateSandboxDirs(dirs []string) error {
	for _, dir := range dirs {
		if err := validateSandboxDir(dir); err != nil {
			return err
		}
	}
	return nil
}

// validateSandboxDir refuses a dir outside the workspace, a ** and a glob as the last element.
func validateSandboxDir(dir string) error {
	if !isBelowWorkspace(dir) {
		return fmt.Errorf("%q must be a path below the workspace, e.g. node_modules", dir)
	}

	slashed := filepath.ToSlash(dir)
	pattern := path.Clean(slashed)
	if _, err := path.Match(pattern, ""); err != nil {
		return fmt.Errorf("%q: %w", dir, err)
	}
	if strings.Contains(pattern, "**") {
		return fmt.Errorf("%q: ** isn't supported; add an entry per level, e.g. */node_modules", dir)
	}

	name := path.Base(pattern)
	if strings.ContainsAny(name, `*?[\`) {
		return fmt.Errorf("%q: the last element can't be a glob", dir)
	}
	return nil
}

// validateSandboxDirsStorage refuses a storage other than StorageDirectory and StorageDisk.
func validateSandboxDirsStorage(storage string) error {
	switch storage {
	case "", StorageDirectory, StorageDisk:
		return nil
	default:
		return fmt.Errorf("unknown storage %q: must be %q or %q", storage, StorageDirectory, StorageDisk)
	}
}

// validateProxy checks the [run.proxy] table.
func validateProxy(proxy Proxy) error {
	if proxy.Mode != "" && proxy.Mode != ModeEnforce && proxy.Mode != ModeMonitor {
		return fmt.Errorf("invalid [run.proxy] mode %q: must be %q or %q", proxy.Mode, ModeEnforce, ModeMonitor)
	}
	if proxy.Backend != "" {
		if err := CheckProxyBackend(proxy.Backend); err != nil {
			return fmt.Errorf("[run.proxy] backend: %w", err)
		}
	}

	for i, cred := range proxy.Credentials {
		if err := validateCredential(cred); err != nil {
			return fmt.Errorf("[[run.proxy.credentials]] entry %d: %w", i+1, err)
		}
	}

	for i, rule := range proxy.AllowedPaths {
		if err := validateAllowedPath(rule); err != nil {
			return fmt.Errorf("[[run.proxy.allowed_paths]] entry %d: %w", i+1, err)
		}
	}

	if err := sandbox.CheckEgressIntegrations(proxy.Integrations); err != nil {
		return fmt.Errorf("[run.proxy] integrations: %w", err)
	}
	return nil
}

// validateCredential checks the entry's shape and characters; hosts, headers and presets are checked when it is resolved.
func validateCredential(cred Credential) error {
	if cred.Secret == "" {
		return fmt.Errorf("secret must not be empty")
	}

	custom := len(cred.Hosts) > 0 || cred.Header != ""
	if cred.Preset != "" && custom {
		return fmt.Errorf("preset %q cannot be combined with hosts or header", cred.Preset)
	}
	if cred.Preset == "" && (len(cred.Hosts) == 0 || cred.Header == "") {
		return fmt.Errorf("set either preset or both hosts and header")
	}

	if err := validateRegistryLogin(cred); err != nil {
		return err
	}

	// Escape sequences could disguise the entry in the approval prompt; Sprint covers every field unescaped
	if entry := fmt.Sprint(cred); !isPrintable(entry) {
		return unprintableCredential(cred, entry)
	}
	return nil
}

// validateRegistryLogin requires a username for registry logins and refuses their keys elsewhere.
func validateRegistryLogin(cred Credential) error {
	if cred.Preset != PresetDockerRegistry {
		if cred.Username != "" {
			return fmt.Errorf("username needs preset %q", PresetDockerRegistry)
		}

		if cred.Push {
			return fmt.Errorf("push needs preset %q", PresetDockerRegistry)
		}

		return nil
	}

	if cred.Username == "" {
		return fmt.Errorf("preset %q needs username", cred.Preset)
	}

	if strings.Contains(cred.Username, ":") {
		return fmt.Errorf("username %q must not contain \":\", which separates it from the password", cred.Username)
	}

	return nil
}

// unprintableCredential names cred's first value with a non-printable character, or the whole entry if none has one.
func unprintableCredential(cred Credential, entry string) error {
	values := []string{
		cred.Preset,
		cred.Header,
		cred.Host,
		cred.Username,
		cred.Secret,
	}
	values = append(values, cred.Hosts...)
	values = append(values, cred.Env...)
	values = append(values, cred.Tools...)
	for _, value := range values {
		if !isPrintable(value) {
			return fmt.Errorf("value %q contains control or non-printable characters", value)
		}
	}
	return fmt.Errorf("entry %q contains control or non-printable characters", entry)
}

// validateAllowedPath checks the rule's host is a single exact name and each of its paths is a valid pattern; the proxy
// checks the host's characters when it loads the rules.
func validateAllowedPath(rule AllowedPath) error {
	host := rule.Host
	if host == "" {
		return fmt.Errorf("host must not be empty")
	}
	if !isExactHostname(host) {
		return fmt.Errorf("host %q must be an exact hostname, without wildcards, port or path", host)
	}

	if len(rule.Paths) == 0 {
		return fmt.Errorf("host %q: paths must not be empty", host)
	}
	for _, pattern := range rule.Paths {
		if err := urlmatch.ValidatePath(pattern); err != nil {
			return fmt.Errorf("host %q: %w", host, err)
		}
	}
	return nil
}

// validateLimits refuses limits that are malformed or zero or below, which docker reads as no limit, so a file the agent can
// edit can't lift them without a prompt.
func validateLimits(limits Limits) error {
	if limits.PidsLimit != "" {
		if n, err := strconv.Atoi(limits.PidsLimit); err != nil || n <= 0 {
			return fmt.Errorf("pids_limit %q: must be a positive whole number", limits.PidsLimit)
		}
	}
	if limits.CPUs != "" {
		if n, err := strconv.ParseFloat(limits.CPUs, 64); err != nil || math.IsNaN(n) || n <= 0 || math.IsInf(n, 0) {
			return fmt.Errorf("cpus %q: must be a positive number", limits.CPUs)
		}
	}
	if limits.Memory != "" {
		if !validMemory.MatchString(limits.Memory) || strings.Trim(limits.Memory, "0bkmgBKMG") == "" {
			return fmt.Errorf("memory %q: must be a positive size, e.g. \"8g\"", limits.Memory)
		}
	}
	return nil
}

// ValidateMarketplace checks marketplace's name, url and plugins.
func ValidateMarketplace(marketplace Marketplace) error {
	if err := validateEntryName("marketplace", marketplace.Name); err != nil {
		return err
	}
	if marketplace.URL == "" {
		return fmt.Errorf("marketplace %q: url must not be empty", marketplace.Name)
	}
	if !isRemoteGitURL(marketplace.URL) {
		return fmt.Errorf("marketplace %q: url %q must be https://, ssh:// or user@host:path", marketplace.Name, marketplace.URL)
	}
	return validatePlugins(marketplace)
}

// validatePlugins checks marketplace's plugin names; a leading '-' would read as a flag.
func validatePlugins(marketplace Marketplace) error {
	kind := fmt.Sprintf("marketplace %q: plugin", marketplace.Name)
	for _, plugin := range marketplace.Plugins {
		if err := validateEntryName(kind, plugin); err != nil {
			return err
		}
		if strings.HasPrefix(plugin, "-") {
			return fmt.Errorf("%s %q: name must not start with \"-\"", kind, plugin)
		}
	}
	return nil
}

// isRemoteGitURL reports whether url reaches git over https or ssh, not a host path or another transport.
func isRemoteGitURL(url string) bool {
	if strings.ContainsAny(url, " \t\n") {
		return false
	}
	if strings.Contains(url, "://") {
		return strings.HasPrefix(url, "https://") || strings.HasPrefix(url, "ssh://")
	}
	return scpGitURL.MatchString(url)
}

// validateAquaPackages refuses an aqua package that isn't <owner>/<name>@<version>, so every package is pinned.
func validateAquaPackages(packages []string) error {
	for _, pkg := range packages {
		if !validAquaPackage.MatchString(pkg) {
			return fmt.Errorf("invalid [build] aqua_packages entry %q: must be <owner>/<name>@<version>", pkg)
		}
	}
	return nil
}

// validateCustomInstalls checks each [[build.custom_installs]] entry and that names are unique within the layer.
func validateCustomInstalls(installs []CustomInstall) error {
	for _, install := range installs {
		if err := validateCustomInstall(install); err != nil {
			return err
		}
	}

	if name, ok := duplicateInstall(installs); ok {
		return fmt.Errorf("custom install %q: name must be unique", name)
	}
	return nil
}

func validateCustomInstall(install CustomInstall) error {
	if err := validateEntryName("custom install", install.Name); err != nil {
		return err
	}
	if len(install.Run) == 0 {
		return fmt.Errorf("custom install %q: run must not be empty", install.Name)
	}
	return nil
}

// validateEntryName checks a marketplace, plugin or custom install name is set and safe; kind names the entry in the error.
func validateEntryName(kind, name string) error {
	if name == "" {
		return fmt.Errorf("%s: name must not be empty", kind)
	}
	if !validRCEntryName.MatchString(name) {
		return fmt.Errorf("%s %q: name must match %s", kind, name, validRCEntryName.String())
	}
	return nil
}

// duplicateInstall returns the first custom install name that appears twice.
func duplicateInstall(installs []CustomInstall) (string, bool) {
	seen := make(map[string]bool, len(installs))
	for _, install := range installs {
		if seen[install.Name] {
			return install.Name, true
		}
		seen[install.Name] = true
	}
	return "", false
}

// isPrintable reports whether s has only printable characters.
func isPrintable(s string) bool {
	return !strings.ContainsFunc(s, func(r rune) bool { return !unicode.IsPrint(r) })
}

// isExactHostname reports whether host names one host: no leading dot, wildcard, path, port, list, space or control
// character.
func isExactHostname(host string) bool {
	unprintable := func(r rune) bool { return unicode.IsSpace(r) || !unicode.IsPrint(r) }
	return !strings.HasPrefix(host, ".") &&
		!strings.ContainsAny(host, "*/:,") &&
		!strings.ContainsFunc(host, unprintable)
}

// isBelowWorkspace reports whether dir is a relative path below the workspace.
func isBelowWorkspace(dir string) bool {
	slashed := filepath.ToSlash(dir)
	return filepath.IsLocal(dir) && !path.IsAbs(slashed) && path.Clean(slashed) != "."
}
