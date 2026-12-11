// Package sidecars builds the global helper images: the proxy and DinD sidecars and the aqua helper.
package sidecars

import (
	"time"
)

// globalImagePrefix starts each global (not namespaced) helper image's name.
const globalImagePrefix = "agentic-"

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
)

// DinD sidecar.
const (
	// DindImageSuffix names the Docker sidecar image's tool label.
	DindImageSuffix = "dind"

	// DindImage is the global (not namespaced) Docker-in-Docker sidecar image.
	DindImage = globalImagePrefix + DindImageSuffix

	// DindImageMaxAge is how old the sidecar image may get before a run rebuilds it.
	DindImageMaxAge = 7 * 24 * time.Hour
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
