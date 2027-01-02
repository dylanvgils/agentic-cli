package cli

import "github.com/dylanvgils/agentic-cli/internal/usecase/watch"

// Shared constants of the package.

// Flag names and shared flag usage.
const (
	baseExactFlagName    = "base-exact"
	aptExactFlagName     = "apt-exact"
	noProxyFlagName      = "no-proxy"
	proxyMonitorFlagName = "proxy-monitor"
	proxyIntegrationFlag = "proxy-integration"
	proxyBackendFlag     = "proxy-backend"
	noDindFlagName       = "no-dind"
	dryRunFlagName       = "dry-run"
	allFlagName          = "all"
	yesFlagName          = "yes"
	formatFlagName       = "format"
	noCacheFlagName      = "no-cache"
	pullFlagName         = "pull"
	allNamespacesUsage   = "operate on all namespaces, not just the active one"
)

// Root flags the watchdog command shares.
const (
	homeFlagName          = watch.FlagHome
	dockerContextFlagName = watch.FlagDockerContext
)

// Values of the config --format flag.
const (
	formatText = "text"
	formatTOML = "toml"
)

const (
	// statusCmdName names the command that shows whether the runtimes are up.
	statusCmdName = "status"

	// proxyLogCmdName names the command that shows what the proxy flagged in a run.
	proxyLogCmdName = "log"

	// watchCmdName names the hidden command a run reruns agentic as, to tear the run down once it exits.
	watchCmdName = "__watch"

	// nested indents a value's sub-lines under it.
	nested = "  "
)
