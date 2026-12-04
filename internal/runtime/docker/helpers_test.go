package docker

import (
	"archive/tar"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dylanvgils/agentic-cli/internal/infra/platform"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
	"github.com/stretchr/testify/require"
)

// testUser is the host user test runs run as.
var testUser = platform.User{UID: 1000, GID: 1000}

// testRunID is the run ID of test runs.
const testRunID sandbox.RunID = "0123456789ab"

// testRunSubnet is the run network's subnet in stubbed network inspects.
const testRunSubnet = "172.19.0.0/16"

// dockerCall records a single run invocation.
type dockerCall struct {
	args []string
}

// dockerStdinCall records a single runWithStdin invocation.
type dockerStdinCall struct {
	args  []string
	input []byte
	// env is what RunWithEnv added to docker's environment
	env []string
}

// tarFile is one file read back from a tar archive.
type tarFile struct {
	header  *tar.Header
	content []byte
}

// fakeRunner is the runner of a newTestClient; unset funcs fail like a missing docker binary.
type fakeRunner struct {
	run            func(args ...string) (string, error)
	runWithStdin   func(r io.Reader, args ...string) (string, error)
	runWithEnv     func(r io.Reader, env []string, args ...string) (string, error)
	runInteractive func(args ...string) error
	stream         func(w io.Writer, args ...string) error

	// progress reports whether the last runInteractive call came through RunProgress.
	progress bool
}

func (f *fakeRunner) Run(args ...string) (string, error) {
	if f.run == nil {
		return "", fmt.Errorf("fake: unexpected docker %v", args)
	}
	return f.run(args...)
}

func (f *fakeRunner) RunWithStdin(r io.Reader, args ...string) (string, error) {
	if f.runWithStdin == nil {
		return "", fmt.Errorf("fake: unexpected docker %v", args)
	}
	return f.runWithStdin(r, args...)
}

func (f *fakeRunner) RunWithEnv(r io.Reader, env []string, args ...string) (string, error) {
	if f.runWithEnv == nil {
		return "", fmt.Errorf("fake: unexpected docker %v", args)
	}
	return f.runWithEnv(r, env, args...)
}

func (f *fakeRunner) RunInteractive(args ...string) error {
	f.progress = false
	return f.interactive(args)
}

func (f *fakeRunner) RunProgress(args ...string) error {
	f.progress = true
	return f.interactive(args)
}

func (f *fakeRunner) Stream(w io.Writer, args ...string) error {
	if f.stream == nil {
		return fmt.Errorf("fake: unexpected docker %v", args)
	}
	return f.stream(w, args...)
}

// interactive runs the runInteractive stub that RunInteractive and RunProgress share.
func (f *fakeRunner) interactive(args []string) error {
	if f.runInteractive == nil {
		return fmt.Errorf("fake: unexpected docker %v", args)
	}
	return f.runInteractive(args...)
}

// stubDocker writes a shell script named "docker" to a temp dir and prepends it to PATH.
func stubDocker(t *testing.T, script string) {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "docker")
	require.NoError(t, os.WriteFile(bin, []byte("#!/bin/sh\n"+script+"\n"), 0o755))
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// newTestClient returns a Client backed by a fakeRunner, for the stub helpers below.
func newTestClient() *Client {
	return &Client{runner: &fakeRunner{}, timing: defaultTiming()}
}

// fakeOf returns the fakeRunner behind a newTestClient.
func fakeOf(client *Client) *fakeRunner {
	return client.runner.(*fakeRunner)
}

// stubDockerRun replaces client.run with fn for the duration of the test.
func stubDockerRun(t *testing.T, client *Client, fn func(...string) (string, error)) {
	t.Helper()
	f := fakeOf(client)
	orig := f.run
	f.run = fn
	t.Cleanup(func() { f.run = orig })
}

// stubDockerRunFixed stubs client.run to always return a fixed output and error.
func stubDockerRunFixed(t *testing.T, client *Client, output string, err error) {
	t.Helper()
	stubDockerRun(t, client, func(_ ...string) (string, error) { return output, err })
}

// stubDockerRunBySubcmd stubs client.run, routing by first arg.
func stubDockerRunBySubcmd(t *testing.T, client *Client, responses map[string]string) {
	t.Helper()
	stubDockerRun(t, client, func(args ...string) (string, error) {
		if out, ok := responses[args[0]]; ok {
			return out, nil
		}
		return "", nil
	})
}

// stubDockerRunCapture replaces client.run with a stub that records calls and fails any
// "verb sub" pair (e.g. "volume inspect") listed in failSubcmds.
func stubDockerRunCapture(t *testing.T, client *Client, failSubcmds ...string) func() []dockerCall {
	t.Helper()
	var calls []dockerCall
	failing := make(map[string]bool, len(failSubcmds))
	for _, s := range failSubcmds {
		failing[s] = true
	}

	stubDockerRun(t, client, func(args ...string) (string, error) {
		calls = append(calls, dockerCall{args: args})
		key := args[0]
		if len(args) > 1 && !strings.HasPrefix(args[1], "-") {
			key += " " + args[1]
		}
		if failing[key] {
			return "", fmt.Errorf("stub: %s failed", key)
		}
		if key == "network inspect" && slices.Contains(args, arg("format", subnetsFormat)) {
			return testRunSubnet + " \n", nil
		}
		return "", nil
	})

	return func() []dockerCall { return calls }
}

// startAndRunTool starts rs's sidecars with the proxy logging to proxyLog, runs its tool and stops the sidecars, as the
// run usecase does; rs gets testUser unless it sets one, as every real run has a host user.
func startAndRunTool(client *Client, rs sandbox.RunSpec, proxyLog string) error {
	if rs.User == nil {
		rs.User = &testUser
	}
	if rs.RunID == "" {
		rs.RunID = testRunID
	}

	sidecars, err := client.StartSidecars(rs, proxyLog)
	if err != nil {
		return err
	}
	defer client.StopSidecars(sidecars)

	return client.RunTool(sidecars)
}

// stubRunInteractive replaces client.runInteractive and runProgress with a mock that records the args of the most recent call.
func stubRunInteractive(t *testing.T, client *Client) func() []string {
	t.Helper()
	var capturedArgs []string

	stubRunInteractiveFunc(t, client, func(args ...string) error {
		capturedArgs = args
		return nil
	})

	return func() []string { return capturedArgs }
}

// stubRunInteractiveFunc replaces client.runInteractive and runProgress with fn for the duration of the test.
func stubRunInteractiveFunc(t *testing.T, client *Client, fn func(...string) error) {
	t.Helper()
	f := fakeOf(client)
	orig := f.runInteractive
	f.runInteractive = fn
	t.Cleanup(func() { f.runInteractive = orig })
}

// argAfter returns the value immediately following flag in args, or "".
func argAfter(args []string, flag string) string {
	for i, a := range args {
		if a == flag && i+1 < len(args) {
			return args[i+1]
		}
	}
	return ""
}

// stubRunInteractiveCapture captures the last client.runInteractive or runProgress call's args and, if present, its
// --file Dockerfile content (read inside the stub before the temp file is removed).
func stubRunInteractiveCapture(t *testing.T, client *Client) func() (args []string, dockerfile string) {
	t.Helper()
	var capturedArgs []string
	var content string

	stubRunInteractiveFunc(t, client, func(a ...string) error {
		capturedArgs = a
		for _, x := range a {
			if p, ok := strings.CutPrefix(x, "--file="); ok {
				b, err := os.ReadFile(p)
				require.NoError(t, err)
				content = string(b)
			}
		}
		return nil
	})

	return func() ([]string, string) { return capturedArgs, content }
}

// hasArg reports whether args contains exactly value.
func hasArg(args []string, value string) bool {
	return slices.Contains(args, value)
}

// hasArgWithPrefix reports whether any arg in args starts with prefix.
func hasArgWithPrefix(args []string, prefix string) bool {
	for _, a := range args {
		if strings.HasPrefix(a, prefix) {
			return true
		}
	}
	return false
}

// stubDindReadyTimeout shortens the sidecar readiness wait so failure paths finish quickly.
func stubDindReadyTimeout(t *testing.T, client *Client) {
	t.Helper()
	orig := client.timing
	client.timing.dindReadyTimeout, client.timing.dindPollInterval = 0, 0
	t.Cleanup(func() { client.timing = orig })
}

// stubDindReadyTimeoutLong makes the readiness wait long enough that only a fail-fast path ends it.
func stubDindReadyTimeoutLong(t *testing.T, client *Client) {
	t.Helper()
	orig := client.timing
	client.timing.dindReadyTimeout = time.Hour
	t.Cleanup(func() { client.timing = orig })
}

// stubDindProbe stubs client.run so the readiness probe always fails and `inspect` reports running as the given state.
func stubDindProbe(t *testing.T, client *Client, running string) {
	t.Helper()
	stubDockerRun(t, client, func(args ...string) (string, error) {
		switch args[0] {
		case "exec":
			return "", fmt.Errorf("stub: dockerd not ready")
		case "inspect":
			return running + "\n", nil
		case "logs":
			return "rootlesskit: failed to setup UID/GID map", nil
		}
		return "", nil
	})
}

// findCall returns the args of the first recorded call whose leading args equal prefix, or nil.
func findCall(calls []dockerCall, prefix ...string) []string {
	for _, c := range calls {
		if len(c.args) >= len(prefix) && slices.Equal(c.args[:len(prefix)], prefix) {
			return c.args
		}
	}
	return nil
}

// stubRunInteractiveError replaces client.runInteractive and runProgress with a stub that always returns err.
func stubRunInteractiveError(t *testing.T, client *Client, err error) {
	t.Helper()
	stubRunInteractiveFunc(t, client, func(...string) error { return err })
}

// stubDindRunDirGrace sets client's run dir grace to d for the duration of the test.
func stubDindRunDirGrace(t *testing.T, client *Client, d time.Duration) {
	t.Helper()
	orig := client.timing
	client.timing.dindRunDirGrace = d
	t.Cleanup(func() { client.timing = orig })
}

// makeDindRunDir creates toolHome/dind/<name> holding a key file, backdated by age, and returns its path.
func makeDindRunDir(t *testing.T, toolHome, name string, age time.Duration) string {
	t.Helper()
	dir := filepath.Join(toolHome, dindDirName, name)
	require.NoError(t, os.MkdirAll(dir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "key.pem"), []byte("key"), 0o600))
	past := time.Now().Add(-age)
	require.NoError(t, os.Chtimes(dir, past, past))
	return dir
}

// stubEgressNetwork stubs an agentic-managed agentic-net with attached as its container count; network rm returns rmErr.
func stubEgressNetwork(t *testing.T, client *Client, attached string, rmErr error) func() []dockerCall {
	t.Helper()
	var calls []dockerCall
	stubDockerRun(t, client, func(args ...string) (string, error) {
		calls = append(calls, dockerCall{args: args})
		switch {
		case slices.Contains(args, "--format={{len .Containers}}"):
			return attached, nil
		case args[1] == "inspect":
			return "agentic-cli\n", nil
		case args[1] == "rm":
			return "", rmErr
		}
		return "", nil
	})
	return func() []dockerCall { return calls }
}

// fakeDaemon is a stub daemon holding owned containers and networks; rm and network rm remove them, failing like
// docker for missing ones.
type fakeDaemon struct {
	containers []ownedResource
	networks   []ownedResource
	calls      []dockerCall
	// failing makes every call whose first args match fail
	failing [][]string
}

// stubDaemon routes client's docker calls to d.
func stubDaemon(t *testing.T, client *Client, d *fakeDaemon) {
	t.Helper()
	stubDockerRun(t, client, d.run)
}

// run answers one docker call.
func (d *fakeDaemon) run(args ...string) (string, error) {
	d.calls = append(d.calls, dockerCall{args: args})
	for _, prefix := range d.failing {
		if len(args) >= len(prefix) && slices.Equal(args[:len(prefix)], prefix) {
			return "", fmt.Errorf("stub: %s failed", strings.Join(prefix, " "))
		}
	}

	name := args[len(args)-1]
	switch {
	case args[0] == "ps":
		return listRows(d.containers, args), nil
	case args[0] == "network" && args[1] == "ls":
		return listRows(d.networks, args), nil
	case args[0] == "rm":
		return "", removeNamed(&d.containers, name, "Error response from daemon: No such container: "+name)
	case args[0] == "network" && args[1] == "rm":
		return "", removeNamed(&d.networks, name, "Error response from daemon: network "+name+" not found")
	case args[0] == "network" && args[1] == "inspect":
		return testRunSubnet + " \n", nil
	}
	return "", nil
}

// names returns the names of d's containers and networks.
func (d *fakeDaemon) names() []string {
	var names []string
	for _, r := range slices.Concat(d.containers, d.networks) {
		names = append(names, r.name)
	}
	return names
}

// removed returns the names d's rm and network rm calls named, in order.
func (d *fakeDaemon) removed() []string {
	var names []string
	for _, c := range d.calls {
		if c.args[0] == "rm" || c.args[0] == "network" && c.args[1] == "rm" {
			names = append(names, c.args[len(c.args)-1])
		}
	}
	return names
}

// listRows renders resources as ownedFormat rows, keeping only the run an --filter=label=agentic.run= arg names.
func listRows(resources []ownedResource, args []string) string {
	run, filtered := "", false
	for _, a := range args {
		if v, ok := strings.CutPrefix(a, "--filter=label="+sandbox.LabelRun+"="); ok {
			run, filtered = v, true
		}
	}

	var b strings.Builder
	for _, r := range resources {
		if filtered && string(r.run) != run {
			continue
		}
		fields := []string{
			r.name,
			r.owner,
			formatLabelTime(r.started),
			string(r.run),
			r.host,
		}
		b.WriteString(strings.Join(fields, "\t") + "\n")
	}
	return b.String()
}

// removeNamed removes name from resources, failing with missing when it isn't there.
func removeNamed(resources *[]ownedResource, name, missing string) error {
	i := slices.IndexFunc(*resources, func(r ownedResource) bool { return r.name == name })
	if i < 0 {
		return errors.New(missing)
	}
	*resources = slices.Delete(*resources, i, i+1)
	return nil
}

// owned returns a resource owned by owner in run, started age ago.
func owned(name, owner string, run sandbox.RunID, age time.Duration) ownedResource {
	return ownedResource{name: name, owner: owner, run: run, started: time.Now().Add(-age)}
}

// stubDockerRunWithStdin replaces client.runWithStdin with fn for the duration of the test.
func stubDockerRunWithStdin(t *testing.T, client *Client, fn func(io.Reader, ...string) (string, error)) {
	t.Helper()
	f := fakeOf(client)
	orig := f.runWithStdin
	f.runWithStdin = fn
	t.Cleanup(func() { f.runWithStdin = orig })
}

// stubDockerRunWithStdinCapture stubs client.runWithStdin to return err, recording each call's args and input.
func stubDockerRunWithStdinCapture(t *testing.T, client *Client, err error) func() []dockerStdinCall {
	t.Helper()
	var calls []dockerStdinCall
	stubDockerRunWithStdin(t, client, func(r io.Reader, args ...string) (string, error) {
		input, readErr := io.ReadAll(r)
		require.NoError(t, readErr)
		calls = append(calls, dockerStdinCall{args: args, input: input})
		return "", err
	})
	return func() []dockerStdinCall { return calls }
}

// stubDockerRunWithEnv replaces client.runWithEnv with fn for the duration of the test.
func stubDockerRunWithEnv(t *testing.T, client *Client, fn func(io.Reader, []string, ...string) (string, error)) {
	t.Helper()
	f := fakeOf(client)
	orig := f.runWithEnv
	f.runWithEnv = fn
	t.Cleanup(func() { f.runWithEnv = orig })
}

// stubDockerRunWithEnvCapture stubs client.runWithEnv to succeed, recording each call's args, input and env.
func stubDockerRunWithEnvCapture(t *testing.T, client *Client) func() []dockerStdinCall {
	t.Helper()
	var calls []dockerStdinCall
	stubDockerRunWithEnv(t, client, func(r io.Reader, env []string, args ...string) (string, error) {
		input, readErr := io.ReadAll(r)
		require.NoError(t, readErr)
		calls = append(calls, dockerStdinCall{args: args, input: input, env: env})
		return "", nil
	})
	return func() []dockerStdinCall { return calls }
}

// readTar returns each regular file in archive by name, with its header.
func readTar(t *testing.T, archive []byte) map[string]tarFile {
	t.Helper()
	files := make(map[string]tarFile)
	tr := tar.NewReader(bytes.NewReader(archive))
	for {
		header, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return files
		}
		require.NoError(t, err)
		content, err := io.ReadAll(tr)
		require.NoError(t, err)
		files[header.Name] = tarFile{header: header, content: content}
	}
}

// stubProxyDocker records client.run calls, answering network inspect with a test subnet and container inspect with running; failSubcmds (e.g. "create") fail.
func stubProxyDocker(t *testing.T, client *Client, running string, failSubcmds ...string) func() []dockerCall {
	t.Helper()
	var calls []dockerCall
	stubDockerRun(t, client, func(args ...string) (string, error) {
		calls = append(calls, dockerCall{args: args})
		switch {
		case slices.Contains(failSubcmds, args[0]):
			return "", fmt.Errorf("stub: %s failed", args[0])
		case len(args) > 1 && args[0] == "network" && args[1] == "inspect" && args[len(args)-1] == networkName:
			return sandbox.LabelProjectVal + "\n", nil
		case len(args) > 1 && args[0] == "network" && args[1] == "inspect":
			return "172.30.0.0/16 \n", nil
		case args[0] == "inspect":
			return running, nil
		}
		return "", nil
	})
	return func() []dockerCall { return calls }
}

// stubProxyReadyTimeout sets client's proxy ready timeout to zero for the duration of the test.
func stubProxyReadyTimeout(t *testing.T, client *Client) {
	t.Helper()
	orig := client.timing
	client.timing.proxyReadyTimeout = 0
	t.Cleanup(func() { client.timing = orig })
}

// exitedPID returns the pid of a process that already exited.
func exitedPID(t *testing.T) int {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	require.NoError(t, cmd.Run())
	return cmd.Process.Pid
}

// newTestProxyHandle returns client's proxy handle for rs.
func newTestProxyHandle(t *testing.T, client *Client, rs toolRun) proxyHandle {
	t.Helper()
	h, err := client.newProxyHandle(rs)
	require.NoError(t, err)
	return h
}

// stubPublishedProxyDocker answers the docker calls StartPublishedProxy makes, with host as the context's endpoint, and
// records them plus the token env file create got; failSubcmds (e.g. "port") fail.
func stubPublishedProxyDocker(t *testing.T, client *Client, host string, failSubcmds ...string) (calls func() []dockerCall, tokenFile func() (path, content string)) {
	t.Helper()
	var recorded []dockerCall
	var path, content string
	stubDockerRun(t, client, func(args ...string) (string, error) {
		recorded = append(recorded, dockerCall{args: args})
		switch {
		case slices.Contains(failSubcmds, args[0]):
			return "", fmt.Errorf("stub: %s failed", args[0])
		case len(args) > 1 && args[0] == "context" && args[1] == "show":
			return "example\n", nil
		case args[0] == "context":
			return host + "\n", nil
		case args[0] == "create":
			for _, a := range args {
				if file, ok := strings.CutPrefix(a, "--env-file="); ok {
					path = file
				}
			}
			data, err := os.ReadFile(path)
			require.NoError(t, err)
			content = string(data)
		case len(args) > 1 && args[0] == "network" && args[1] == "inspect":
			return sandbox.LabelProjectVal + "\n", nil
		case args[0] == "inspect":
			return "true", nil
		case args[0] == "port":
			return "127.0.0.1:49153\n", nil
		}
		return "", nil
	})
	return func() []dockerCall { return recorded }, func() (string, string) { return path, content }
}

// testCredentials is one header credential with a test secret.
// testProxyCA stands in for the CA the run usecase issues when the proxy decrypts.
var testProxyCA = &sandbox.ProxyCA{
	CertPEM: []byte("test-ca-cert"),
	KeyPEM:  []byte("test-ca-key"),
}

var testCredentials = []sandbox.Credential{
	{
		Name:    "EXAMPLE_API_KEY",
		Hosts:   []string{"api.example.test"},
		Headers: []string{"X-Api-Key"},
		Secret:  "test-secret",
	},
}

// newProxyRun returns spec as a run on agentic-run-abc with a temp proxy log, run as testUser unless spec sets a user.
func newProxyRun(t *testing.T, spec sandbox.RunSpec) toolRun {
	t.Helper()
	if spec.User == nil {
		spec.User = &testUser
	}
	if spec.RunID == "" {
		spec.RunID = testRunID
	}
	return toolRun{RunSpec: spec, proxyLog: filepath.Join(t.TempDir(), "proxy_abc.jsonl"), network: "agentic-run-abc"}
}

// stubRunTempDir points the OS temp dir at a test dir and creates testRunID's run temp dir in it.
func stubRunTempDir(t *testing.T) {
	t.Helper()
	t.Setenv("TMPDIR", t.TempDir())
	require.NoError(t, sandbox.CreateRunTempDir(testRunID))
}

// otherRunID is a second run's ID.
const otherRunID sandbox.RunID = "ba9876543210"
