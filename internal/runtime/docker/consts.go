package docker

import (
	"github.com/dylanvgils/agentic-cli/internal/image/sidecars"
	"github.com/dylanvgils/agentic-cli/internal/image/toolimage"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// Shared constants of the package.

// Networks.
const (
	// networkName is the shared network proxies reach the internet through; tools never join it.
	networkName = "agentic-net"
)

// Inspect formats.
const (
	// projectLabelFormat prints a resource's sandbox.LabelProject value.
	projectLabelFormat = `{{index .Labels "` + sandbox.LabelProject + `"}}`
)

// Container flags.
const (
	// pullNeverFlag runs only a local image.
	pullNeverFlag = "--pull=never"

	// readOnlyFlag gives a container a read-only root filesystem.
	readOnlyFlag = "--read-only"

	// rmFlag removes a container when it exits.
	rmFlag = "--rm"

	// initScript runs its args and reaps orphans; with --init, Ctrl+Z would freeze the tool.
	initScript = `"$@"; exit $?`

	// loopbackNoProxy keeps loopback traffic off the proxy.
	loopbackNoProxy = "localhost,127.0.0.1"
)

// DinD sidecar.
const (
	// dindHostAlias is the sidecar's network alias, so DOCKER_HOST is stable across runs.
	dindHostAlias = "agentic-docker"

	// dindDirName is the subdirectory under the agentic home holding per-run dirs.
	dindDirName = "dind"
)

// Proxy sidecar.
const (
	// proxyURL is the proxy's address for the tool's proxy settings.
	proxyURL = "http://" + sidecars.ProxyHostAlias + ":" + sidecars.ProxyPort // NOSONAR - proxy on the internal network; HTTPS stays TLS via CONNECT

	// proxyRunMountDir is the proxy's anonymous volume holding the CA and credentials, copied in before it starts.
	proxyRunMountDir = "/run/agentic-proxy"

	// proxyCredentialsSubdir is the proxy-owned dir in proxyRunMountDir holding the files, so the proxy can delete them once loaded.
	proxyCredentialsSubdir = "credentials"

	// proxyCredentialsFile holds the credential list in proxyCredentialsDir.
	proxyCredentialsFile = "credentials.json"

	// dryRunCAPlaceholder stands in for the proxy CA cert in dry-run output.
	dryRunCAPlaceholder = "<proxy CA cert>"
)

// Labels agentic puts on images and containers.
const (
	// labelTrue is the value of a label that is only set when it applies.
	labelTrue = "true"

	// -- Identity: which image this is --

	// labelNamespace records the namespace an image belongs to, recovered from the image name at stamp time.
	labelNamespace = "agentic.namespace"

	// labelTool records the name of the tool baked into the image (e.g. "claude").
	labelTool = "agentic.tool"

	// -- Build provenance: what went into the image and how to rebuild it --

	// labelCLIVersion records the agentic CLI version (buildinfo.Version) that built the image.
	labelCLIVersion = "agentic.version"

	// labelBase records the extra-layer versions actually detected inside the built image
	// (see collectBaseLabel) - what `agentic inspect` shows as "what is this image?".
	labelBase = "agentic.base"

	// labelRequestedBases records the bases asked for by flag or config.
	labelRequestedBases = "agentic.base.requested"

	// labelVersionArgs records each layer's resolved version; update rebuilds when it changes.
	labelVersionArgs = "agentic.version-args"

	// labelVersionPins records the pinned layer versions, which update replays.
	labelVersionPins = "agentic.version-pins"

	// labelApt records the comma-separated apt packages installed, recovered verbatim by
	// RecoverList so `agentic update` can merge in new packages without dropping old ones.
	labelApt = "agentic.apt"

	// labelAqua records the comma-separated aqua packages installed, recovered by RecoverList for `agentic update`.
	labelAqua = "agentic.aqua"

	// labelCustomInstalls records the comma-separated custom_installs names, for `agentic inspect` and the instructions block.
	labelCustomInstalls = "agentic.custom-installs"

	// labelCustomInstallsHash records agentichome.CustomInstallsHash of the custom_installs, the key `agentic update`
	// uses to read their run commands back from $AGENTIC_HOME instead of the current .agenticrc.toml.
	labelCustomInstallsHash = "agentic.custom-installs.hash"

	// labelToolVersion records the detected tool version, read via its version script (see runVersionScript).
	labelToolVersion = "agentic.tool.version"

	// labelToolDefinition records a custom tool's DefinitionHash.
	labelToolDefinition = "agentic.tool.definition"

	// labelInstallChecksumSkipped marks an image whose install script wasn't verified.
	labelInstallChecksumSkipped = "agentic.install-checksum-skipped"

	// labelProxyTrust marks a tool image whose entrypoint trusts the proxy CA, set by its Dockerfile.
	labelProxyTrust = toolimage.ProxyTrustLabel

	// -- Timestamps --

	// labelBuilt records the UTC timestamp at which the image was built.
	labelBuilt = "agentic.built"

	// labelPulled records when `docker build --pull` last ran, so `agentic update` can throttle automatic re-pulls.
	labelPulled = "agentic.pulled"

	// -- Sidecar ownership --

	// labelOwner records the tool container a sidecar or its network serves, or the pidOwner of a tool container.
	labelOwner = "agentic.owner"

	// labelHost scopes a pid owner to the host its process runs on.
	labelHost = "agentic.host"

	// labelStarted records when a sidecar or its network was created.
	labelStarted = "agentic.started"

	// -- Derived images --

	// labelDockerdParent records the full ID of the tool image a dockerd image was built from.
	labelDockerdParent = "agentic.dockerd.parent"

	// -- Cache --

	// labelCacheBust records the CACHEBUST build-arg baked into the tool stage, reused verbatim on cache-hit rebuilds.
	labelCacheBust = "agentic.cachebust"

	// labelAptRefreshed records the APT_REFRESH build arg: the apt install day.
	labelAptRefreshed = "agentic.apt.refreshed"

	// labelInputsHash records toolimage.InputsHash, for the inputs without their own label.
	labelInputsHash = "agentic.inputs.hash"
)
