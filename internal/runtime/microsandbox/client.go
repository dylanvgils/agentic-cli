// Package microsandbox runs the microsandbox CLI (msb) as a subprocess.
package microsandbox

import (
	"errors"
	"fmt"
	"io"
	"os/exec"
	"regexp"

	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/infra/cmdlog"
	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// binary is the microsandbox CLI looked up on PATH.
const binary = "msb"

// errNotInstalled is returned when the msb binary is not on PATH.
var errNotInstalled = errors.New("msb not found on PATH; install microsandbox (docs.microsandbox.dev)")

var versionRe = regexp.MustCompile(`[0-9]+(\.[0-9]+)+`)

// runner executes msb CLI invocations; tests swap in a fake.
type runner interface {
	// Run executes `msb <args>` and returns combined stdout+stderr.
	Run(args ...string) (string, error)
	// RunWithStdin executes `msb <args>` with r piped to stdin and returns combined stdout+stderr.
	RunWithStdin(r io.Reader, args ...string) (string, error)
	// RunInteractive executes `msb <args>` attached to the default streams, with env added to its environment.
	RunInteractive(env []string, args ...string) error
}

// Client runs msb commands.
type Client struct {
	runner runner
	// tools are the known tools, matched against image names.
	tools *tools.Registry
}

// execRunner runs the msb binary found on PATH.
type execRunner struct {
	sandbox.Exec
}

// New returns a Client that runs the msb binary found on PATH, recording its commands to log.
func New(log *cmdlog.Log, registry *tools.Registry) *Client {
	return &Client{
		runner: newExecRunner(log),
		tools:  registry,
	}
}

// Capabilities reports what msb runs offer; msb injects credentials and enforces the allowlist itself, but keeps no
// log, so there's no monitor mode, unless agenticProxy routes egress through agentic-proxy. Docker runs as root inside
// the VM.
func (c *Client) Capabilities(agenticProxy bool) sandbox.Capabilities {
	caps := sandbox.Capabilities{
		Features: sandbox.Features{
			Proxy:               true,
			Dind:                true,
			CredentialInjection: true,
			PortsWithProxy:      true,
			ProxyIntegrations:   true, // no proxy settings needed
			// No DindLimits: dockerd shares the VM's CPUs and memory
		},
		// The VM boundary stands in for a read-only root and dropped capabilities: the guest keeps a writable root
		// discarded on exit, and its own capabilities
		Isolation: sandbox.Isolation{Boundary: sandbox.BoundaryVM},
	}
	if agenticProxy {
		caps.ProxyMonitor = true
		caps.PathRules = true
		caps.CredentialsViaProxy = true
		caps.EgressViaProxy = true
	}
	return caps
}

// Available returns an error with an install hint when msb is not on PATH.
func (c *Client) Available() error {
	if _, err := exec.LookPath(binary); err != nil {
		return errNotInstalled
	}
	return nil
}

// Version returns the installed msb version.
func (c *Client) Version() (string, error) {
	out, err := c.runner.Run("--version")
	if err != nil {
		return "", err
	}

	v := versionRe.FindString(out)
	if v == "" {
		return "", fmt.Errorf("no version in msb --version output: %q", out)
	}
	return v, nil
}

func (r execRunner) RunInteractive(env []string, args ...string) error {
	return r.Attached(iostreams.Default().Out, env, args...)
}

// newExecRunner returns an execRunner recording its commands to log.
func newExecRunner(log *cmdlog.Log) execRunner {
	return execRunner{sandbox.Exec{
		Bin:      binary,
		NotFound: errNotInstalled,
		Log:      log,
	}}
}
