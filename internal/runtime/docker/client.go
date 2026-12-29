// Package docker runs the docker CLI as a subprocess.
package docker

import (
	"errors"
	"io"
	"time"

	"github.com/dylanvgils/agentic-cli/internal/image/layers"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/infra/cmdlog"
	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// errNotInstalled is returned when the docker binary is not on PATH.
var errNotInstalled = errors.New("docker not found on PATH")

// runner executes docker CLI invocations; tests swap in a fake.
type runner interface {
	// Run executes `docker <args>` and returns only stdout.
	Run(args ...string) (string, error)
	// RunWithStdin executes `docker <args>` with r piped to stdin and returns only stdout.
	RunWithStdin(r io.Reader, args ...string) (string, error)
	// RunCombined executes `docker <args>` and returns stdout and stderr mixed.
	RunCombined(args ...string) (string, error)
	// RunInteractive executes `docker <args>` attached to the default streams, for the tool container.
	RunInteractive(args ...string) error
	// RunProgress executes `docker <args>` like RunInteractive but with stdout on Err too, for progress.
	RunProgress(args ...string) error
	// Stream executes `docker <args>` with stdout written to w; stderr goes into the error.
	Stream(w io.Writer, args ...string) error
}

// Client runs docker commands against one Docker context.
type Client struct {
	// context is passed as `docker --context`; empty uses the docker CLI's own active context.
	context string
	runner  runner
	timing  timing
	// tools are the known tools, matched against image names.
	tools *tools.Registry
	// layers are the runtime layers tool images build on.
	layers *layers.Set
}

// timing holds the Client's waits and grace periods, so tests can shorten them.
type timing struct {
	dindReadyTimeout     time.Duration
	dindPollInterval     time.Duration
	dindProgressInterval time.Duration
	// dindRunDirGrace keeps a concurrent run's not-yet-started run dir from being swept.
	dindRunDirGrace time.Duration
	// sidecarOrphanGrace spares a starting run's sidecars; must outlast dindReadyTimeout.
	sidecarOrphanGrace time.Duration
	// proxyReadyTimeout is how long a decrypting proxy gets to log its ready line; still running after it counts as started.
	proxyReadyTimeout time.Duration
	proxyPollInterval time.Duration
}

// execRunner runs the docker binary found on PATH.
type execRunner struct {
	sandbox.Exec
}

// New returns a Client for the given Docker context (empty = the docker CLI's active context), recording its commands
// to log.
func New(context string, log *cmdlog.Log, registry *tools.Registry, set *layers.Set) *Client {
	return &Client{
		context: context,
		runner:  newExecRunner(log),
		timing:  defaultTiming(),
		tools:   registry,
		layers:  set,
	}
}

// Context returns the Docker context the client runs against.
func (c *Client) Context() string {
	return c.context
}

// UseContext points the client at another Docker context (empty = the docker CLI's active context).
func (c *Client) UseContext(context string) {
	c.context = context
}

// Capabilities reports what Docker runs offer and how they isolate the tool.
func (c *Client) Capabilities() sandbox.Capabilities {
	return sandbox.Capabilities{
		Features: sandbox.Features{
			Proxy:               true,
			ProxyMonitor:        true,
			Dind:                true,
			DindLimits:          true,
			CredentialInjection: true,
			RegistryLogins:      true,
			PathRules:           true,
			ProxyIntegrations:   true,
			PidsLimit:           true,
			// No PortsWithProxy: Docker publishes no ports of a container only on an internal network
		},
		Isolation: sandbox.Isolation{
			Boundary:            sandbox.BoundaryContainer,
			ReadOnlyRoot:        true, // --read-only plus tmpfs ephemeral dirs
			DropsPrivileges:     true, // --cap-drop=ALL and no-new-privileges
			CredentialsViaProxy: true,
			EgressViaProxy:      true,
		},
	}
}

// run executes `docker <args>` and returns only stdout.
func (c *Client) run(args ...string) (string, error) {
	return c.runner.Run(c.withContext(args)...)
}

// runWithStdin executes `docker <args>` with r piped to stdin and returns only stdout.
func (c *Client) runWithStdin(r io.Reader, args ...string) (string, error) {
	return c.runner.RunWithStdin(r, c.withContext(args)...)
}

// runInteractive executes `docker <args>` with inherited stdin, for the tool container.
func (c *Client) runInteractive(args ...string) error {
	return c.runner.RunInteractive(c.withContext(args)...)
}

// runProgress executes `docker <args>` for build/pull progress, kept out of data.
func (c *Client) runProgress(args ...string) error {
	return c.runner.RunProgress(c.withContext(args)...)
}

// stream executes `docker <args>` with stdout written to w.
func (c *Client) stream(w io.Writer, args ...string) error {
	return c.runner.Stream(w, c.withContext(args)...)
}

// logs executes `docker logs <args>` and returns what the container wrote to both streams.
func (c *Client) logs(args ...string) (string, error) {
	logsArgs := append([]string{"logs"}, args...)
	return c.runner.RunCombined(c.withContext(logsArgs)...)
}

// withContext prepends "--context <name>" to args when a context is set.
func (c *Client) withContext(args []string) []string {
	if c.context == "" {
		return args
	}
	return append([]string{"--context", c.context}, args...)
}

func (r execRunner) RunInteractive(args ...string) error {
	return r.Attached(iostreams.Default().Out, nil, args...)
}

func (r execRunner) RunProgress(args ...string) error {
	return r.Attached(iostreams.Default().Err, nil, args...)
}

// newExecRunner returns an execRunner recording its commands to log.
func newExecRunner(log *cmdlog.Log) execRunner {
	return execRunner{sandbox.Exec{
		Bin:      "docker",
		NotFound: errNotInstalled,
		Log:      log,
	}}
}

// defaultTiming returns the waits and grace periods real runs use.
func defaultTiming() timing {
	return timing{
		dindReadyTimeout:     90 * time.Second,
		dindPollInterval:     time.Second,
		dindProgressInterval: 15 * time.Second,
		dindRunDirGrace:      10 * time.Minute,
		sidecarOrphanGrace:   5 * time.Minute,
		proxyReadyTimeout:    500 * time.Millisecond,
		proxyPollInterval:    50 * time.Millisecond,
	}
}
