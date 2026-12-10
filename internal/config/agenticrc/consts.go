package agenticrc

// Shared constants of the package.

const (
	// DefaultNamespace is the image namespace used when neither a flag nor .agenticrc.toml sets one.
	DefaultNamespace = "agentic"

	// CredentialsSetting is the guarded key of the proxy credentials, which read host secrets and send them out.
	CredentialsSetting = "run.proxy.credentials"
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

// Credential presets; github goes to every tool, the others only to the tools that use them.
const (
	PresetAnthropic  = "anthropic"
	PresetOpenAI     = "openai"
	PresetOpenRouter = "openrouter"
	// PresetGitHub is the gh CLI and GitHub API token
	PresetGitHub = "github"
	// PresetCopilot covers github's hosts plus the Copilot API
	PresetCopilot = "copilot"
)
