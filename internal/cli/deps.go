package cli

import (
	"errors"
	"time"

	"github.com/dylanvgils/agentic-cli/internal/config/agentichome"
	"github.com/dylanvgils/agentic-cli/internal/image/layers"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/image/tools/builtin"
	"github.com/dylanvgils/agentic-cli/internal/infra/cmdlog"
	"github.com/dylanvgils/agentic-cli/internal/infra/github"
	"github.com/dylanvgils/agentic-cli/internal/infra/platform"
	"github.com/dylanvgils/agentic-cli/internal/infra/secretstore"
	"github.com/dylanvgils/agentic-cli/internal/infra/selfupdate"
	"github.com/dylanvgils/agentic-cli/internal/infra/version/fetch"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
	"github.com/dylanvgils/agentic-cli/internal/runtime/microsandbox"
	"github.com/dylanvgils/agentic-cli/internal/usecase/aqua"
	"github.com/dylanvgils/agentic-cli/internal/usecase/build"
	"github.com/dylanvgils/agentic-cli/internal/usecase/clean"
	"github.com/dylanvgils/agentic-cli/internal/usecase/preload"
	"github.com/dylanvgils/agentic-cli/internal/usecase/run"
	"github.com/dylanvgils/agentic-cli/internal/usecase/sidecar"
	"github.com/dylanvgils/agentic-cli/internal/usecase/toolruns"
	"github.com/dylanvgils/agentic-cli/internal/usecase/update"
	"github.com/dylanvgils/agentic-cli/internal/usecase/upgradecheck"
	"github.com/dylanvgils/agentic-cli/internal/usecase/volumes"
	"github.com/dylanvgils/agentic-cli/internal/usecase/watch"
)

// upstreamFetchTimeout bounds each latest-version lookup.
const upstreamFetchTimeout = 5 * time.Second

var (
	// commandLog records the docker and msb commands of an `agentic run`, which opens it in the run's log dir.
	commandLog = cmdlog.New()

	// toolRegistry is the tools agentic builds and runs.
	toolRegistry = newToolRegistry()

	// layerSet is the runtime layers tool images build on.
	layerSet = layers.Builtin()

	// dockerClient is the Docker client every command uses; persistentPreRunE points it at the resolved context.
	dockerClient dockerAPI = docker.New("", commandLog, toolRegistry, layerSet)

	// msbClient runs tools for `agentic run --runtime microsandbox` and manages their images and volumes.
	msbClient msbAPI = microsandbox.New(commandLog)

	// secretStore keeps named secrets in the OS keychain; persistentPreRunE rebuilds it for the resolved home.
	secretStore = secretstore.New(defaultToolHome())

	// githubToken is the token for agentic's own GitHub calls.
	githubToken = github.NewToken(currentSecretStore{})

	// githubTransport sends githubToken to GitHub only.
	githubTransport = githubToken.Transport()

	// upstreamClient looks up the tools' latest released versions for `agentic update`.
	upstreamClient update.Upstream = fetch.Fetcher{
		Transport: githubTransport,
		Timeout:   upstreamFetchTimeout,
	}

	// releasesClient fetches and installs agentic's own releases for `agentic upgrade` and the upgrade check.
	releasesClient upgradecheck.Releases = selfupdate.Releases{Transport: githubTransport}

	// watchdogs starts the watchdog that tears each run down once agentic exits.
	watchdogs watchdogStarter = spawnedWatchdogs{}
)

// currentSecretStore reads the current secretStore, which persistentPreRunE replaces.
type currentSecretStore struct{}

// dockerAPI is the subset of *docker.Client the cli and the usecases it calls use.
type dockerAPI interface {
	aqua.Docker
	build.Docker
	clean.Docker
	update.Docker
	run.Docker
	sidecar.Docker
	toolruns.Docker
	volumes.Docker

	Context() string
	UseContext(context string)
	CurrentContext() (string, error)
	CheckDaemon() error
	CreateVolume(name, chownImage string, owner platform.User) error
	ListRunningContainers() ([]*docker.ContainerInfo, error)
	ListContexts() ([]string, error)
	Version() (string, error)
}

// msbAPI is the subset of *microsandbox.Client the usecases the cli calls use.
type msbAPI interface {
	run.Microsandbox
	toolruns.Microsandbox
	clean.ImageCleaner
	preload.Microsandbox
	volumes.Store

	Available() error
	ListRunning() ([]*microsandbox.Sandbox, error)
	Version() (string, error)
}

// watchdogStarter returns the watchdog for runs on a Docker context.
type watchdogStarter interface {
	For(dockerContext string) run.Watchdog
}

// spawnedWatchdogs reruns this executable's watch command as each run's watchdog.
type spawnedWatchdogs struct{}

func (spawnedWatchdogs) For(dockerContext string) run.Watchdog {
	return watch.NewSpawner(watchCmdName, dockerContext)
}

// Get reads name from secretStore.
func (currentSecretStore) Get(name string) ([]byte, secretstore.Entry, error) {
	return secretStore.Get(name)
}

// newToolRegistry returns the registry of the built-in tools.
func newToolRegistry() *tools.Registry {
	builtinTools := builtin.Tools()
	return tools.NewRegistry(builtinTools...)
}

// addCustomTools adds the stored tools' names to toolRegistry, returning why any were skipped.
func addCustomTools() error {
	stored, err := agentichome.LoadCustomTools(toolHome)
	for _, t := range stored {
		knowErr := toolRegistry.Know(t.Name)
		err = errors.Join(err, knowErr)
	}
	return err
}
