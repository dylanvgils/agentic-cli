package run

import (
	"fmt"
	"slices"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// runEnv checks c's env and credentials and adds the trust and marketplace vars.
func runEnv(c runConfig, files runFiles, mounts mountSet, marketplaceNames []string) ([]string, error) {
	env := c.Env
	proxyEnabled := c.Egress.Mode.Enabled()
	if err := validateEnv(env, proxyEnabled, c.Dind.Enabled, c.Egress.Integrations); err != nil {
		return nil, err
	}

	if err := credentialSetup(c, mounts, env); err != nil {
		return nil, err
	}

	if files.CA != nil {
		if err := checkProxyTrustEnv(env); err != nil {
			return nil, err
		}
		env = append(env, proxyTrustEnv()...)
	}

	// Tells entrypoint.sh exactly which names to register instead of globbing.
	if len(marketplaceNames) > 0 {
		names := strings.Join(marketplaceNames, ",")
		env = append(env, sandbox.EnvEntry(sandbox.MarketplacesEnv, names))

		if plugins := marketplacePlugins(c.Marketplaces); len(plugins) > 0 {
			list := strings.Join(plugins, ",")
			env = append(env, sandbox.EnvEntry(sandbox.MarketplacePluginsEnv, list))
		}
	}

	return env, nil
}

// validateEnv rejects entries that override an env var agentic manages.
func validateEnv(entries []string, proxyEnabled, dindEnabled bool, integrations []string) error {
	for _, entry := range entries {
		key, _, _ := strings.Cut(entry, "=")
		if !isReservedEnvName(key, proxyEnabled, dindEnabled, integrations) {
			continue
		}

		if !isReservedEnvName(key, false, dindEnabled, integrations) {
			return fmt.Errorf("--env or [run] env: %q is set by the egress proxy, which is on by default; remove it or turn the proxy off", key)
		}

		return fmt.Errorf("--env: %q is managed by agentic and cannot be overridden", key)
	}

	return nil
}

// isReservedEnvName reports whether key is an env var agentic manages in a run with or without the proxy and dind, or one
// of the integrations sets, so an env entry can't override it.
func isReservedEnvName(key string, proxyEnabled, dindEnabled bool, integrations []string) bool {
	return sandbox.IsReservedEnvName(key, proxyEnabled, dindEnabled) ||
		slices.Contains(sandbox.IntegrationEnvNames(integrations), key)
}
