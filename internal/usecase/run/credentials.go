package run

import (
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/config/agentichome"
	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/image/layers"
	"github.com/dylanvgils/agentic-cli/internal/image/toolimage"
	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
	"github.com/dylanvgils/agentic-cli/internal/network/credentials"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// resolveCredentials reads the secrets of approved's credentials, refusing any unapproved entry.
func (s *Service) resolveCredentials(approved agentichome.Approved, toolHome string) ([]credentials.Resolved, error) {
	declared := approved.Config().Run.Proxy.Credentials
	if len(declared) == 0 {
		return nil, nil
	}

	// Checked here too, so no caller can read a secret the user hasn't approved
	state, err := agentichome.LoadState(toolHome)
	if err != nil {
		return nil, fmt.Errorf("load credential approvals: %w", err)
	}

	isCredentials := func(s agenticrc.GuardedSetting) bool { return s.Key == agenticrc.CredentialsSetting }
	for _, layer := range approved.Layers() {
		approvedSettings := state.ApprovedSettingsOf(layer.Path)
		changed := layer.ChangedSettings(approvedSettings, agenticrc.PhaseRun)
		if slices.ContainsFunc(changed, isCredentials) {
			return nil, fmt.Errorf("proxy credentials in %s are new or changed and not approved", layer.Path)
		}
	}

	return credentials.Resolve(declared, s.secrets)
}

// checkProxyTrust warns that a skipped entrypoint leaves a Java image without the proxy CA and refuses an image without the
// trust label.
func checkProxyTrust(target Target, info *docker.ImageInfo) error {
	if target.SkipEntrypoint {
		if info != nil && info.HasLayer(layers.JavaName) {
			logging.Warn("skipping the entrypoint: Java won't trust the proxy CA")
		}
		return nil
	}

	if info == nil || info.ProxyTrust {
		return nil
	}
	return fmt.Errorf("%s can't trust the proxy CA, so TLS to credential and path rule hosts would fail; rebuild it with \"agentic update %s\"", target.ImageName, target.ToolName)
}

// credentialSetup checks c's credentials against the run; the runtime sets the placeholders itself. A no-op without
// credentials.
func credentialSetup(c runConfig, mounts mountSet, env []string) error {
	if len(c.Egress.Credentials) == 0 {
		return nil
	}
	if c.Runtime.Caps.CredentialsViaProxy && !c.Egress.Mode.Enabled() {
		return fmt.Errorf("proxy credentials need the egress proxy, which is disabled")
	}

	if err := checkCredentialPaths(c.Egress.Credentials, mounts); err != nil {
		return err
	}
	return checkCredentialEnv(c, env)
}

// sandboxCredentials returns resolved as named sandbox credentials.
func sandboxCredentials(resolved []credentials.Resolved) []sandbox.Credential {
	creds := make([]sandbox.Credential, 0, len(resolved))
	for i, r := range resolved {
		cred := sandboxCredential(r, i+1)
		creds = append(creds, cred)
	}

	return creds
}

// sandboxCredential returns r, the run's number-th credential, as a sandbox credential.
func sandboxCredential(r credentials.Resolved, number int) sandbox.Credential {
	name, aliases := credentialNames(r, number)

	return sandbox.Credential{
		Name:     name,
		Aliases:  aliases,
		Hosts:    r.Hosts,
		Headers:  r.Headers,
		Secret:   r.Value,
		HostEnv:  r.HostEnv,
		Format:   r.Format,
		Username: r.Username,
	}
}

// credentialNames returns r's env vars; a registry login has none, so it gets an internal name.
func credentialNames(r credentials.Resolved, number int) (name string, aliases []string) {
	if len(r.Env) == 0 {
		return sandbox.RegistryEnvPrefix + strconv.Itoa(number), nil
	}

	return r.Env[0], r.Env[1:]
}

// checkCredentialEnv refuses env entries agentic or c's credentials set, since a forwarded host value would leak the real
// secret, and credential env names agentic manages.
func checkCredentialEnv(c runConfig, env []string) error {
	hostEnv := hostEnvNames(c.Egress.Credentials)
	if err := checkEnvOverrides(env, hostEnv); err != nil {
		return err
	}

	for _, r := range c.Egress.Credentials {
		for _, name := range r.Env {
			if err := checkCredentialEnvName(c, name, env, hostEnv); err != nil {
				return err
			}
		}
	}
	return nil
}

// checkCredentialEnvName refuses a credential env name agentic manages or env sets.
func checkCredentialEnvName(c runConfig, name string, env, hostEnv []string) error {
	managed := isReservedEnvName(name, true, c.Dind.Enabled, c.Egress.Integrations) ||
		isProxyTrustEnvName(name) ||
		slices.Contains(hostEnv, name)
	if managed {
		return fmt.Errorf("credential env %q is managed by agentic", name)
	}
	if slices.ContainsFunc(env, func(entry string) bool { return envKey(entry) == name }) {
		return fmt.Errorf("--env: %q is set by a proxy credential and cannot be overridden", name)
	}
	return nil
}

// checkEnvOverrides refuses env entries for hostEnv names.
func checkEnvOverrides(env, hostEnv []string) error {
	for _, entry := range env {
		name := envKey(entry)
		if slices.Contains(hostEnv, name) {
			return fmt.Errorf("--env: %q is set by a proxy credential's host and cannot be overridden", name)
		}
	}
	return nil
}

// checkCredentialPaths refuses secrets inside cwd or a host path mounted into the tool container.
// Approval covers a secret's path, not its content, so the agent must not be able to read or replace the file.
func checkCredentialPaths(resolved []credentials.Resolved, mounts mountSet) error {
	roots := mounts.hostPaths()
	if cwd, err := os.Getwd(); err == nil {
		roots = append(roots, cwd)
	}

	for _, r := range resolved {
		if r.Path == "" {
			continue
		}
		if root, ok := findRoot(r.Path, roots); ok {
			return fmt.Errorf("credential secret %s is inside %s, which the tool container can access", r.Path, root)
		}
	}

	return nil
}

// hostEnvNames returns the env names creds' hosts set, e.g. GH_HOST.
func hostEnvNames(creds []credentials.Resolved) []string {
	var names []string
	for _, r := range creds {
		for _, entry := range r.HostEnv {
			names = append(names, envKey(entry))
		}
	}
	return names
}

// envKey returns the name part of a KEY=VALUE or bare KEY entry.
func envKey(entry string) string {
	key, _, _ := strings.Cut(entry, "=")
	return key
}

// isProxyTrustEnvName reports whether name carries the proxy CA or is pointed at its bundle by agentic.
func isProxyTrustEnvName(name string) bool {
	trustNames := toolimage.ProxyTrustEnvNames()
	return name == sandbox.ProxyCAEnvName || slices.Contains(trustNames, name)
}

// describeInjection lists each credential's hosts and secret source for the per-run notice; never the secret itself.
func describeInjection(creds []credentials.Resolved) string {
	parts := make([]string, 0, len(creds))
	for _, cred := range creds {
		parts = append(parts, fmt.Sprintf("%s (%s)", strings.Join(cred.Hosts, ", "), cred.Source))
	}
	return strings.Join(parts, "; ")
}

// warnNotices warns with each credential's notice.
func warnNotices(creds []credentials.Resolved) {
	for _, cred := range creds {
		if cred.Notice != "" {
			logging.Warn(cred.Notice)
		}
	}
}
