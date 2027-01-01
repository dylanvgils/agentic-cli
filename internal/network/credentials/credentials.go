// Package credentials resolves [[run.proxy.credentials]] entries into secrets a runtime swaps in for the placeholders the tool sends.
package credentials

import (
	"fmt"
	"net"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/infra/redact"
	"github.com/dylanvgils/agentic-cli/internal/infra/secretstore"
	"github.com/dylanvgils/agentic-cli/internal/infra/urlmatch"
	"github.com/dylanvgils/agentic-cli/internal/network/proxy"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// tenantLabel matches a tenant host's own lowercase DNS label.
var tenantLabel = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?$`)

// resolver reads entry secrets from files or the secret store.
type resolver struct {
	secrets Store
}

// Resolved is one config entry with its secret read.
type Resolved struct {
	// Credential isn't embedded, as its String would hide Origin
	Credential sandbox.Credential
	Origin
}

// Secret is a secret read from its source.
type Secret struct {
	// Value is the trimmed secret
	Value redact.String
	Origin
}

// Origin is where a secret came from.
type Origin struct {
	// Notice warns about the secret, e.g. its expiry; empty when none
	Notice string
	// Source describes where the secret came from, for display
	Source string
	// Path is the host file the secret was read from, empty for non-file sources
	Path string
}

// Resolve checks entries and reads their secrets.
func Resolve(entries []agenticrc.Credential, secrets Store) ([]Resolved, error) {
	if err := Check(entries); err != nil {
		return nil, err
	}

	res := resolver{secrets: secrets}
	var resolved []Resolved
	var all []proxy.Credential
	for i, entry := range entries {
		r, err := res.resolveEntry(entry, i+1)
		if err != nil {
			return nil, fmt.Errorf("credential %d (%s): %w", i+1, describe(entry), err)
		}

		resolved = append(resolved, r)
		all = append(all, validationCredential(r.Credential, i))
	}

	if err := proxy.ValidateCredentials(all); err != nil {
		return nil, fmt.Errorf("credentials: %w", err)
	}
	return resolved, nil
}

// ResolveSecret reads spec's secret, store:<name> or a file path.
func ResolveSecret(spec string, secrets Store) (Secret, error) {
	return resolver{secrets: secrets}.readSecret(spec)
}

// Check validates entries without reading any secret.
func Check(entries []agenticrc.Credential) error {
	if err := checkPresets(entries); err != nil {
		return fmt.Errorf("credentials: %w", err)
	}

	var env, hostEnv []string
	for i, entry := range entries {
		e, err := checkEntry(entry)
		if err != nil {
			return fmt.Errorf("credential %d (%s): %w", i+1, describe(entry), err)
		}
		env = append(env, e.env...)
		hostEnv = append(hostEnv, e.hostEnv...)
	}
	if err := checkEnv(env, hostEnv); err != nil {
		return fmt.Errorf("credentials: %w", err)
	}
	return nil
}

// ForProxy returns cred as the proxy's credential for placeholder.
func ForProxy(cred sandbox.Credential, placeholder string) proxy.Credential {
	return proxy.Credential{
		Hosts:          cred.Hosts,
		Headers:        cred.Headers,
		Placeholder:    placeholder,
		Secret:         cred.Secret,
		Registry:       cred.IsRegistryLogin(),
		PullOnly:       cred.PullOnly,
		ExchangesToken: cred.ExchangesToken,
	}
}

// RegistryHosts returns the hosts entries log docker in to.
func RegistryHosts(entries []agenticrc.Credential) []string {
	var hosts []string
	for _, entry := range entries {
		if entry.Preset == agenticrc.PresetDockerRegistry {
			hosts = append(hosts, entry.Host)
		}
	}

	return hosts
}

// PullOnlyHosts returns the registry hosts entries may only pull from.
func PullOnlyHosts(entries []agenticrc.Credential) []string {
	var hosts []string
	for _, entry := range entries {
		if entry.PullOnly() {
			hosts = append(hosts, entry.Host)
		}
	}

	return hosts
}

// Hosts returns the hosts entries cover without reading any secret; an entry with an unknown preset is skipped.
func Hosts(entries []agenticrc.Credential) []string {
	var hosts []string
	for _, entry := range entries {
		if e, err := expand(entry); err == nil {
			hosts = append(hosts, e.hosts...)
		}
	}
	return hosts
}

// checkEntry expands entry and checks it has valid env names, which no tool could send the placeholder without.
func checkEntry(entry agenticrc.Credential) (preset, error) {
	e, err := expand(entry)
	if err != nil {
		return preset{}, err
	}

	// A registry login goes in the docker client config instead
	if e.registry {
		return e, nil
	}

	if len(e.env) == 0 {
		return preset{}, fmt.Errorf("needs env, as the tool must send the placeholder")
	}
	for _, name := range e.env {
		if !sandbox.IsPortableEnvName(name) {
			return preset{}, fmt.Errorf("invalid env name %q", name)
		}
	}
	return e, nil
}

// resolveEntry expands the checked entry with number and reads its secret.
func (res resolver) resolveEntry(entry agenticrc.Credential, number int) (Resolved, error) {
	e, err := expand(entry)
	if err != nil {
		return Resolved{}, err
	}

	secret, err := res.readSecret(entry.Secret)
	if err != nil {
		return Resolved{}, err
	}

	name, aliases := envNames(e.env, number)
	cred := sandbox.Credential{
		Name:           name,
		Aliases:        aliases,
		Hosts:          e.hosts,
		Headers:        e.headers,
		Secret:         secret.Value,
		HostEnv:        e.hostEnv,
		Format:         e.format,
		Username:       entry.Username,
		PullOnly:       entry.PullOnly(),
		ExchangesToken: e.exchangesToken,
	}

	validation := validationCredential(cred, 0)
	if err := proxy.ValidateCredential(validation); err != nil {
		return Resolved{}, err
	}

	return Resolved{
		Credential: cred,
		Origin:     secret.Origin,
	}, nil
}

// envNames returns env's name and aliases, or an internal name if it's empty.
func envNames(env []string, number int) (name string, aliases []string) {
	if len(env) == 0 {
		return sandbox.RegistryEnvPrefix + strconv.Itoa(number), nil
	}

	return env[0], env[1:]
}

// expand returns the entry's hosts, headers and env, from its preset or its own fields; an explicit env
// replaces a preset's, and a host its hosts.
func expand(entry agenticrc.Credential) (preset, error) {
	if entry.Preset == "" {
		return expandCustom(entry)
	}

	return expandPreset(entry)
}

// expandCustom returns the own hosts, header and env of an entry without a preset.
func expandCustom(entry agenticrc.Credential) (preset, error) {
	if entry.Host != "" {
		return preset{}, fmt.Errorf("host needs a preset that takes one, e.g. \"github\"")
	}

	return preset{
		hosts:   entry.Hosts,
		headers: []string{entry.Header},
		env:     entry.Env,
	}, nil
}

// expandPreset returns entry's preset with the entry's env and host applied.
func expandPreset(entry agenticrc.Credential) (preset, error) {
	p, ok := presets[entry.Preset]
	if !ok {
		return preset{}, fmt.Errorf("unknown preset %q", entry.Preset)
	}

	if p.registry {
		return withRegistry(p, entry)
	}

	if len(entry.Env) > 0 {
		p.env = entry.Env
	}

	if entry.Host == "" {
		return p, nil
	}

	if p.tenant == nil {
		return preset{}, fmt.Errorf("preset %q doesn't take host", entry.Preset)
	}
	return withTenant(p, entry.Host)
}

// withRegistry returns p for the registry at entry's host.
func withRegistry(p preset, entry agenticrc.Credential) (preset, error) {
	if len(entry.Env) > 0 {
		return preset{}, fmt.Errorf("preset %q doesn't take env, as docker reads the login from its config", entry.Preset)
	}

	if entry.Host == "" {
		return preset{}, fmt.Errorf("preset %q needs host", entry.Preset)
	}

	if slices.Contains(dockerHubHosts, entry.Host) {
		return preset{}, fmt.Errorf("host %q is Docker Hub, which preset %q doesn't support", entry.Host, entry.Preset)
	}

	if !isRegistryHost(entry.Host) {
		return preset{}, fmt.Errorf("host %q %s", entry.Host, registryHostRule)
	}

	p.hosts = []string{entry.Host}
	return p, nil
}

// isRegistryHost reports whether host is a lowercase DNS name with a dot.
func isRegistryHost(host string) bool {
	return strings.Contains(host, ".") &&
		host == urlmatch.NormalizeHost(host) &&
		urlmatch.ValidHost(host) &&
		net.ParseIP(host) == nil
}

// withTenant returns p with host's tenant hosts and env.
func withTenant(p preset, host string) (preset, error) {
	t := p.tenant
	label, ok := strings.CutSuffix(host, "."+t.domain)
	if !ok || !tenantLabel.MatchString(label) {
		return preset{}, fmt.Errorf("host %q "+tenantHostRule, host, t.domain)
	}

	hosts := make([]string, len(t.hosts))
	for i, template := range t.hosts {
		hosts[i] = strings.ReplaceAll(template, tenantHost, host)
	}
	p.hosts = hosts
	p.hostEnv = []string{sandbox.EnvEntry(t.env, host)}
	p.format = t.format
	return p, nil
}

// checkPresets refuses github with copilot, which covers it.
func checkPresets(entries []agenticrc.Credential) error {
	gitHub := slices.ContainsFunc(entries, hasPreset(agenticrc.PresetGitHub))
	copilot := slices.ContainsFunc(entries, hasPreset(agenticrc.PresetCopilot))
	if gitHub && copilot {
		return fmt.Errorf(
			"presets %q and %q can't be combined: copilot already includes github's hosts; keep only copilot, or limit github's tools",
			agenticrc.PresetGitHub,
			agenticrc.PresetCopilot,
		)
	}
	return nil
}

// checkEnv refuses a placeholder env name in two entries and a host env name with two values.
func checkEnv(env, hostEnv []string) error {
	placeholderEnv := make(map[string]bool)
	for _, name := range env {
		if placeholderEnv[name] {
			return fmt.Errorf("%s is set by more than one entry", name)
		}
		placeholderEnv[name] = true
	}

	seen := make(map[string]string)
	for _, entry := range hostEnv {
		name, value, _ := strings.Cut(entry, "=")
		if other, ok := seen[name]; ok && other != value {
			return fmt.Errorf("%s is set to both %s and %s", name, other, value)
		}
		seen[name] = value
	}
	return nil
}

// validationCredential returns cred with the i-th stand-in placeholder, for validation.
func validationCredential(cred sandbox.Credential, i int) proxy.Credential {
	placeholder := fmt.Sprintf("agentic-validate-%08d", i)
	return ForProxy(cred, placeholder)
}

// readSecret parses spec, reads its secret and checks the value.
func (res resolver) readSecret(spec string) (Secret, error) {
	source, err := res.parseSource(spec)
	if err != nil {
		return Secret{}, err
	}
	data, notice, err := source.Resolve()
	if err != nil {
		return Secret{}, err
	}
	value, err := secretstore.CheckValue(source.String(), data)
	if err != nil {
		return Secret{}, err
	}

	return Secret{
		Value: redact.String(value),
		Origin: Origin{
			Notice: notice,
			Source: source.String(),
			Path:   sourcePath(source),
		},
	}, nil
}

// sourcePath returns source's host file, empty for other sources.
func sourcePath(source SecretSource) string {
	if file, ok := source.(fileSource); ok {
		return file.path
	}
	return ""
}

// describe names an entry in errors.
func describe(entry agenticrc.Credential) string {
	if entry.Preset == agenticrc.PresetDockerRegistry && entry.Host != "" {
		return "preset " + entry.Preset + ", " + entry.Host
	}

	if entry.Preset != "" {
		return "preset " + entry.Preset
	}
	return strings.Join(entry.Hosts, ", ")
}

// hasPreset returns a predicate matching entries with preset.
func hasPreset(preset string) func(agenticrc.Credential) bool {
	return func(entry agenticrc.Credential) bool { return entry.Preset == preset }
}
