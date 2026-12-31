package toolimage

// toolStage names each image's final tool stage.
const toolStage = "tool"

// EntrypointPath is each tool image's entrypoint script.
const EntrypointPath = "/usr/local/bin/entrypoint.sh"

// ProxyTrustLabel marks a tool image that trusts the proxy CA; older images ignore it.
const ProxyTrustLabel = "agentic.proxy-trust"

// Microsandbox dockerd image.
const (
	// DockerdImageSuffix names the dockerd image's tool label and is appended to the tool image it derives from.
	DockerdImageSuffix = "dockerd"

	// DockerdInit is the PID 1 inside a microsandbox VM that runs dockerd and powers the VM off once it stops.
	DockerdInit = "/usr/local/bin/agentic-dockerd-init"

	// DockerdEntrypoint gives the tool's docker CLI its config, then runs the tool's entrypoint.
	DockerdEntrypoint = "/usr/local/bin/agentic-dockerd-entrypoint"

	// MicrosandboxHostAlias names the host from a microsandbox guest, through the guest's /etc/hosts.
	MicrosandboxHostAlias = "host.microsandbox.internal"
)
