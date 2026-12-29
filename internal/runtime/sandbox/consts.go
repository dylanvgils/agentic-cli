package sandbox

// Shared constants of the package.

// Labels every runtime puts on its agentic resources.
const (
	// LabelProject marks every resource agentic created, paired with LabelProjectVal, to scope cleanup and listing.
	LabelProject = "project"

	LabelProjectVal = "agentic-cli"

	// LabelRun records the run a resource belongs to, so a teardown finds it by run ID alone.
	LabelRun = "agentic.run"
)

// Env vars agentic sets in the tool container.
const (
	// ProxyCAEnvName carries the proxy CA cert PEM into the tool, which agentic sets when proxy credentials are configured.
	ProxyCAEnvName = "AGENTIC_PROXY_CA"

	// ToolHomeEnv is the tool's state dir in the container.
	ToolHomeEnv = "TOOL_HOME"

	// MarketplacesEnv lists the names of the mounted plugin marketplaces.
	MarketplacesEnv = "AGENTIC_MARKETPLACES"

	// MarketplacePluginsEnv lists the plugins to install, each as <marketplace>/<plugin>.
	MarketplacePluginsEnv = "AGENTIC_MARKETPLACE_PLUGINS"

	// RegistryEnvPrefix starts the internal names of the Docker registry logins.
	RegistryEnvPrefix = "AGENTIC_REGISTRY_"

	// DockerConfigDataEnv is the docker client config in base64, for the dockerd image's entrypoint.
	DockerConfigDataEnv = "AGENTIC_DOCKER_CONFIG"

	// SkipEntrypointEnv makes the dockerd image's entrypoint skip the tool's.
	SkipEntrypointEnv = "AGENTIC_SKIP_ENTRYPOINT"

	// DockerHostEnv, DockerTLSVerifyEnv, DockerCertPathEnv and DockerConfigEnv point the docker CLI at the DinD sidecar.
	DockerHostEnv      = "DOCKER_HOST"
	DockerTLSVerifyEnv = "DOCKER_TLS_VERIFY"
	DockerCertPathEnv  = "DOCKER_CERT_PATH"
	DockerConfigEnv    = "DOCKER_CONFIG"
)

// Maven proxy endpoint env, read by the image's Maven settings.
const (
	MavenProxyHostEnv     = "AGENTIC_MAVEN_PROXY_HOST"
	MavenProxyPortEnv     = "AGENTIC_MAVEN_PROXY_PORT"
	MavenProxyUserEnv     = "AGENTIC_MAVEN_PROXY_USER"
	MavenProxyPasswordEnv = "AGENTIC_MAVEN_PROXY_PASSWORD"
)

// Default resource limits, the last fallback when neither flags nor config set one.
const (
	DefaultPidsLimit = "1024"
	DefaultCPUs      = "4"
	DefaultMemory    = "4g"
)

// Container and host addresses.
const (
	// WorkspaceContainerPath is the fixed in-container path the workspace directory is mounted at.
	WorkspaceContainerPath = "/workspace"

	// PortLoopback is the only host address ports are published on.
	PortLoopback = "127.0.0.1"
)
