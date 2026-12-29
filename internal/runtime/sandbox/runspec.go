package sandbox

import (
	"slices"

	"github.com/dylanvgils/agentic-cli/internal/infra/platform"
)

// RunSpec describes the tool run a user asked for, independent of the runtime that executes it.
type RunSpec struct {
	// RunID keys every per-run resource
	RunID          RunID
	Image          string
	ToolHome       string
	ContainerHome  string
	User           *platform.User // host user the tool runs as; nil until set, as 0:0 is root
	TTY            bool           // stdin is a terminal
	Mounts         []Mount
	Env            []string
	Ports          []PortMapping
	SkipEntrypoint bool
	ToolArgs       []string // passed to the entrypoint, or run as the command when it's skipped
	EphemeralDirs  []EphemeralDir
	Limits         ResourceLimits
	// Credentials are secrets the runtime keeps out of the tool, substituting each for its placeholder on requests to its
	// hosts; never print them
	Credentials []Credential

	// What the run gets; each runtime decides how to provide and enforce it
	Egress EgressPolicy
	Dind   DindSpec
}

// EphemeralDir is a dir the tool may write outside its mounts, emptied when the run exits; Path may use $CONTAINER_HOME.
type EphemeralDir struct {
	Path string
	Size string // cap on its contents, e.g. "1g"; empty means the runtime's default
}

// ProxyEnabled reports whether the run's egress goes through the proxy.
func (rs RunSpec) ProxyEnabled() bool {
	return rs.Egress.Mode.Enabled()
}

// HasRegistryLogins reports whether the run logs docker in to a registry.
func (rs RunSpec) HasRegistryLogins() bool {
	return slices.ContainsFunc(rs.Credentials, Credential.IsRegistryLogin)
}

// HasSidecars reports whether the run starts a proxy or Docker daemon sidecar.
func (rs RunSpec) HasSidecars() bool {
	return rs.ProxyEnabled() || rs.Dind.Enabled
}
