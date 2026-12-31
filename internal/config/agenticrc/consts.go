package agenticrc

// Shared constants of the package.

const (
	// DefaultNamespace is the image namespace used when neither a flag nor .agenticrc.toml sets one.
	DefaultNamespace = "agentic"

	// CredentialsSetting is the guarded key of the proxy credentials, which read host secrets and send them out.
	CredentialsSetting = "run.proxy.credentials"

	// DockerContextSetting is the guarded key of the Docker context.
	DockerContextSetting = "docker_context"

	// RootSetting is the guarded key that stops loading outer files.
	RootSetting = "root"

	// ToolsSetting is the guarded key of the tool files.
	ToolsSetting = "tools"
)

// ModeEnforce and ModeMonitor are the only valid Proxy.Mode values, besides unset "" (treated as ModeEnforce).
const (
	ModeEnforce = "enforce"
	ModeMonitor = "monitor"
)

// BackendNative and BackendAgentic are the only valid Proxy.Backend values, besides unset "" (the runtime's default).
const (
	BackendNative  = "native"
	BackendAgentic = "agentic"
)

// Run.SandboxDirsStorage values; unset is StorageDirectory.
const (
	StorageDirectory = "directory"
	StorageDisk      = "disk"
)

// Credential presets.
const (
	PresetAnthropic      = "anthropic"
	PresetOpenAI         = "openai"
	PresetOpenRouter     = "openrouter"
	PresetGitHub         = "github"
	PresetCopilot        = "copilot"
	PresetDockerRegistry = "docker-registry"
)

// CredentialPresets are the valid Preset values, sorted.
var CredentialPresets = []string{
	PresetAnthropic,
	PresetCopilot,
	PresetDockerRegistry,
	PresetGitHub,
	PresetOpenAI,
	PresetOpenRouter,
}
