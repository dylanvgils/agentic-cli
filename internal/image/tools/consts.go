package tools

import (
	"time"

	"github.com/dylanvgils/agentic-cli/internal/image/tool"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// Shared constants of the package.

// Tool names: Configs keys, container users and binaries.
const (
	toolClaude   = "claude"
	toolCopilot  = "copilot"
	toolOpencode = "opencode"
	toolPi       = "pi"

	// toolStage names each image's final tool stage.
	toolStage = "tool"
)

// noMarketplaces skips marketplace registration in toolEntrypoint.
const noMarketplaces = ""

// Runtime layers; an extra layer's name is also its stage name.
const (
	// BaseLayer is the name of the foundational runtime layer.
	BaseLayer = "debian"

	// baseStageName names the base stage and its layerPackages entry.
	baseStageName = "base"

	// LayerDocker is the Docker CLI layer.
	LayerDocker = "docker"

	// LayerDotnet is the .NET SDK layer.
	LayerDotnet = "dotnet"

	// LayerGo is the Go toolchain layer.
	LayerGo = "go"

	// LayerJava is the Java (Temurin JDK) layer.
	LayerJava = "java"

	// LayerNode is the Node.js layer.
	LayerNode = "node"
)

// Tool image layout.
const (
	// ToolsDirName is the subdirectory under $TOOL_HOME where each tool's persistent state lives.
	ToolsDirName = tool.ToolsDirName

	// globalImagePrefix starts each global (not namespaced) helper image's name.
	globalImagePrefix = "agentic-"

	// toolHomeVar is the host-side mount placeholder for the agentic data directory.
	toolHomeVar = "$TOOL_HOME"

	// entrypointPath is each tool image's entrypoint script.
	entrypointPath = "/usr/local/bin/entrypoint.sh"

	// mavenSettingsTemplatePath is the Maven proxy settings template in java images.
	mavenSettingsTemplatePath = "/etc/agentic/maven/settings.xml"

	// mavenSettingsPath is where the entrypoint renders the template.
	mavenSettingsPath = "/tmp/agentic-maven-settings.xml"
)

// apt steps around each install.
const (
	aptUpdate  = "apt-get update -yq"
	aptCleanup = "rm -rf /var/lib/apt/lists/*"
)

// Proxy sidecar.
const (
	// ProxyImageSuffix names the proxy image's tool label.
	ProxyImageSuffix = "proxy"

	// ProxyImage is the proxy sidecar's image name. It is global, not namespaced: content only
	// depends on CLI version and registry, since allowlist/log config is passed via env vars at run time.
	ProxyImage = globalImagePrefix + ProxyImageSuffix

	// ProxyHostAlias and ProxyPort are the proxy sidecar's address on the tool's network.
	ProxyHostAlias = "agentic-proxy"
	ProxyPort      = "3128"

	// ProxyModulePath is the module containing the proxy entrypoint (cmd/proxy); must match go.mod's
	// module line exactly, since buildinfo.DevSourceDir also uses it to locate the dev build context.
	ProxyModulePath = "github.com/dylanvgils/agentic-cli"

	// ProxyCAEnvName carries the proxy CA cert PEM into the tool container; set by agentic when proxy credentials are configured.
	ProxyCAEnvName = sandbox.ProxyCAEnvName

	// ProxyTrustLabel marks a tool image that trusts the proxy CA; older images ignore it.
	ProxyTrustLabel = "agentic.proxy-trust"
)

// DinD sidecar and microsandbox dockerd.
const (
	// DindImageSuffix names the Docker sidecar image's tool label.
	DindImageSuffix = "dind"

	// DindImage is the global (not namespaced) Docker-in-Docker sidecar image.
	DindImage = globalImagePrefix + DindImageSuffix

	// DindImageMaxAge is how old the sidecar image may get before a run rebuilds it.
	DindImageMaxAge = 7 * 24 * time.Hour

	// DockerdImageSuffix names the dockerd image's tool label and is appended to the tool image it derives from.
	DockerdImageSuffix = "dockerd"

	// DockerdInit is the PID 1 inside a microsandbox VM that runs dockerd and powers the VM off once it stops.
	DockerdInit = "/usr/local/bin/agentic-dockerd-init"

	// MicrosandboxHostAlias names the host from a microsandbox guest, through the guest's /etc/hosts.
	MicrosandboxHostAlias = "host.microsandbox.internal"
)

// aqua helper image.
const (
	// AquaImageSuffix names the aqua helper image's tool label.
	AquaImageSuffix = "aqua"

	// AquaImage is the global image the `agentic aqua` commands run aqua in.
	AquaImage = globalImagePrefix + AquaImageSuffix

	// AquaWorkDir holds aqua's data and config; a tmpfs at run time.
	AquaWorkDir = "/tmp/aqua"

	// AquaRun runs aqua with its args on the aqua.yaml after the token line on stdin and prints the output.
	AquaRun = "/usr/local/bin/agentic-aqua-run"

	// AquaUpdate bumps the aqua.yaml after the token line on stdin and prints it, then aqua's log; ParseAquaUpdate splits them.
	AquaUpdate = "/usr/local/bin/agentic-aqua-update"

	// AquaLogMarker separates the updated aqua.yaml from aqua's log in AquaUpdate's output.
	AquaLogMarker = "--- agentic: aqua log ---"

	// AquaStdinFormat is AquaRun's and AquaUpdate's stdin: the GitHub token's line, empty without one, then the aqua.yaml.
	AquaStdinFormat = "%s\n%s"

	// AquaTokenEnv is the env var aqua reads its GitHub token from, on the host too.
	AquaTokenEnv = "GITHUB_TOKEN"
)
