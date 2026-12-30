package sandbox

// Boundary is what separates the tool from the host.
type Boundary int

const (
	// BoundaryContainer is a container on the host's kernel.
	BoundaryContainer Boundary = iota
	// BoundaryVM is a VM with its own kernel.
	BoundaryVM
)

// Capabilities are what a runtime offers: the features a run can need, and how the runtime isolates the tool. Both are
// embedded, so their fields read directly on a Capabilities.
type Capabilities struct {
	Features
	Isolation
}

// Features are the run features only some runtimes offer.
type Features struct {
	// PullOnlyCredentials limit a Docker registry login to pulls.
	PullOnlyCredentials bool
	// ProxyMonitor is the proxy's monitor mode, which logs hosts instead of blocking them.
	ProxyMonitor bool
	// DindLimits cap the Docker daemon's processes, CPUs and memory.
	DindLimits bool
	// PathRules are allowlist entries for only some paths of a host.
	PathRules bool
	// PidsLimit is a cap on the number of processes.
	PidsLimit bool
	// PortsWithProxy publishes ports on a run whose egress goes through the proxy.
	PortsWithProxy bool
}

// Isolation is how a runtime isolates the tool and enforces its controls; a run never needs it, so it's never missing.
type Isolation struct {
	// Boundary is what separates the tool from the host.
	Boundary Boundary
	// ReadOnlyRoot is a read-only root filesystem whose only writable dirs are the mounts and the run's ephemeral dirs.
	ReadOnlyRoot bool
	// DropsPrivileges drops all Linux capabilities and blocks privilege escalation.
	DropsPrivileges bool
	// CredentialsViaProxy means the proxy injects the credentials, so they turn it on.
	CredentialsViaProxy bool
	// EgressViaProxy means agentic-proxy enforces the allowlist, answering 403.
	EgressViaProxy bool
}

// WithAgenticProxy returns c plus what agentic-proxy offers on every runtime.
func (c Capabilities) WithAgenticProxy() Capabilities {
	c.ProxyMonitor = true
	c.PullOnlyCredentials = true
	c.PathRules = true
	c.CredentialsViaProxy = true
	c.EgressViaProxy = true
	return c
}
