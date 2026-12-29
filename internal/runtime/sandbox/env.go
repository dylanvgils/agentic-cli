package sandbox

import (
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/infra/platform"
)

// envFlagPrefix starts each --env flag EnvArgs builds.
const envFlagPrefix = "--env="

// configEnvNames are env vars agentic sets for every run.
var configEnvNames = []string{
	ToolHomeEnv,
	"CONTAINER_HOME", // the container user's home
	MarketplacesEnv,
	MarketplacePluginsEnv,
	ProxyCAEnvName,
	DockerConfigDataEnv,
	SkipEntrypointEnv,
}

// proxyEnvNames point the tool at the egress proxy; overriding one would silently bypass the allowlist or break egress.
// Both cases, as tools read either.
var proxyEnvNames = []string{
	"HTTP_PROXY",
	"HTTPS_PROXY",
	"http_proxy",
	"https_proxy",
	"NO_PROXY",
	"no_proxy",
	"NODE_USE_ENV_PROXY",
}

// dindEnvNames point the tool's docker CLI at its Docker daemon; overriding one would bypass it.
var dindEnvNames = []string{
	DockerHostEnv,
	DockerTLSVerifyEnv,
	DockerCertPathEnv,
	"DOCKER_CONTEXT", // a context would pick another daemon
	DockerConfigEnv,  // a config could set a context or credential helpers
}

// portableEnvName matches a portable environment variable name.
var portableEnvName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// terminalEnvNames are host vars forwarded into the sandbox; not reserved, so an env entry can override one.
var terminalEnvNames = []string{
	"COLORTERM",
	"TERM",
	"TERM_PROGRAM",
	"TERM_PROGRAM_VERSION",
	"NO_COLOR",
	"FORCE_COLOR",
}

// IsReservedEnvName reports whether key is an env var agentic manages in a run with or without the proxy and dind, so an
// env entry can't override it.
func IsReservedEnvName(key string, proxy, dind bool) bool {
	return slices.Contains(configEnvNames, key) ||
		strings.HasPrefix(key, RegistryEnvPrefix) ||
		(proxy && slices.Contains(proxyEnvNames, key)) ||
		(dind && slices.Contains(dindEnvNames, key))
}

// EnvEntry returns key=value.
func EnvEntry(key, value string) string {
	return key + "=" + value
}

// EnvArg returns the --env flag setting key to value.
func EnvArg(key, value string) string {
	return Arg("env", EnvEntry(key, value))
}

// ProxyEnv returns the env pointing a tool at the proxy at url; NODE_USE_ENV_PROXY makes Node read it.
func ProxyEnv(url, noProxy string) []string {
	return []string{
		EnvEntry("HTTP_PROXY", url),
		EnvEntry("HTTPS_PROXY", url),
		EnvEntry("http_proxy", url),
		EnvEntry("https_proxy", url),
		EnvEntry("NO_PROXY", noProxy),
		EnvEntry("no_proxy", noProxy),
		EnvEntry("NODE_USE_ENV_PROXY", "1"),
	}
}

// IsPortableEnvName reports whether name is a portable environment variable name.
func IsPortableEnvName(name string) bool {
	return portableEnvName.MatchString(name)
}

// ResolveEnv returns the sandbox env: terminal vars and host timezone, then env entries; later entries win.
func ResolveEnv(env []string) []string {
	terminal := terminalEnv()
	tz := platform.Timezone()
	timezone := timezoneEnv(tz)
	entries := entryEnv(env)
	return slices.Concat(terminal, timezone, entries)
}

// EnvArgs returns ResolveEnv(env) as --env flags.
func EnvArgs(env []string) []string {
	return RepeatArg("env", ResolveEnv(env))
}

// RedactEnvArgs returns a copy of args with each --env=KEY=VALUE flag's value masked, for logs; bare keys stay.
func RedactEnvArgs(args []string) []string {
	redacted := slices.Clone(args)
	for i, a := range args {
		entry, isEnv := strings.CutPrefix(a, envFlagPrefix)
		if !isEnv {
			continue
		}
		if key, _, isPair := strings.Cut(entry, "="); isPair {
			redacted[i] = envFlagPrefix + key + "=***"
		}
	}
	return redacted
}

// terminalEnv returns the terminal vars set on the host.
func terminalEnv() []string {
	var resolved []string
	for _, key := range terminalEnvNames {
		if val := os.Getenv(key); val != "" {
			resolved = append(resolved, EnvEntry(key, val))
		}
	}
	return resolved
}

// timezoneEnv returns TZ for the host timezone tz, or nothing when it couldn't be detected.
func timezoneEnv(tz string) []string {
	if tz != "" {
		return []string{EnvEntry("TZ", tz)}
	}
	return nil
}

// entryEnv keeps env entries: "KEY=VALUE" as is, a bare "KEY" only when set on the host, for the runtime to read it there.
func entryEnv(env []string) []string {
	var resolved []string
	for _, entry := range env {
		if key, _, ok := strings.Cut(entry, "="); ok {
			resolved = append(resolved, entry)
		} else if _, set := os.LookupEnv(key); set {
			resolved = append(resolved, key)
		}
	}
	return resolved
}
