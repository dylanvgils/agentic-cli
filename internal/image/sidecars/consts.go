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

	// ProxyImage is the global proxy image; its run config comes from env.
	ProxyImage = globalImagePrefix + ProxyImageSuffix

	// ProxyHostAlias and ProxyPort are the proxy sidecar's address on the tool's network.
	ProxyHostAlias = "agentic-proxy"
	ProxyPort      = "3128"

	// ProxyModulePath is the proxy's module; it must match go.mod (buildinfo.DevSourceDir uses it).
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

	// AquaRun runs aqua with its args on the aqua.yaml from stdin.
	AquaRun = "/usr/local/bin/agentic-aqua-run"

	// AquaUpdate prints the bumped aqua.yaml from stdin, then aqua's log.
	AquaUpdate = "/usr/local/bin/agentic-aqua-update"

	// AquaLogMarker separates the updated aqua.yaml from aqua's log in AquaUpdate's output.
	AquaLogMarker = "--- agentic: aqua log ---"

	// AquaStdinFormat is the aqua scripts' stdin: a token line (may be empty), then the aqua.yaml.
	AquaStdinFormat = "%s\n%s"
)
