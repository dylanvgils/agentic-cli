package run

import (
	"encoding/json"
	"flag"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/dylanvgils/agentic-cli/internal/config/agentichome"
	"github.com/dylanvgils/agentic-cli/internal/config/agentichome/agentichometest"
	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/config/precedence"
	"github.com/dylanvgils/agentic-cli/internal/image/marketplace"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/image/tools/builtin"
	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
	"github.com/dylanvgils/agentic-cli/internal/network/credentials"
	"github.com/dylanvgils/agentic-cli/internal/network/proxy"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
	"github.com/dylanvgils/agentic-cli/internal/runtime/microsandbox/microsandboxtest"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// update rewrites golden files instead of comparing against them.
var update = flag.Bool("update", false, "rewrite golden files in testdata")

// testRunID is the run ID of test runs.
const testRunID sandbox.RunID = "0123456789ab"

// fakeWatchdog implements Watchdog, recording each spawn; err is what Spawn returns, and a non-nil onSpawn runs first.
// fakeCommandLog records the paths Open was called with and how often Close was, failing Open with openErr.
type fakeCommandLog struct {
	opened  []string
	closed  int
	openErr error
}

func (f *fakeCommandLog) Open(path string) error {
	f.opened = append(f.opened, path)
	return f.openErr
}

func (f *fakeCommandLog) Close() error {
	f.closed++
	return nil
}

type fakeWatchdog struct {
	spawned []sandbox.RunRef
	err     error
	onSpawn func(run sandbox.RunRef)
}

func (f *fakeWatchdog) Spawn(run sandbox.RunRef) error {
	if f.onSpawn != nil {
		f.onSpawn(run)
	}
	f.spawned = append(f.spawned, run)
	return f.err
}

// fakeToolUpdates implements ToolUpdates; a nil offer succeeds without offering anything.
type fakeToolUpdates struct {
	offer func(u ToolUpdate, prompter Prompter) error
}

func (f *fakeToolUpdates) Offer(u ToolUpdate, prompter Prompter) error {
	if f.offer == nil {
		return nil
	}
	return f.offer(u, prompter)
}

// fakeSidecarImages implements SidecarImages; a nil ensure succeeds.
type fakeSidecarImages struct {
	ensure func(proxy, dind bool, registry string) error
}

func (f *fakeSidecarImages) Ensure(proxy, dind bool, registry string) error {
	if f.ensure == nil {
		return nil
	}
	return f.ensure(proxy, dind, registry)
}

// toolConfig returns tool name's config, empty for an unknown tool.
func toolConfig(name string) tools.Tool {
	registry := builtinRegistry()
	cfg, _ := registry.Builtin(name)
	return cfg
}

// projectTool returns a valid project tool definition named testtool.
func projectTool() agenticrc.Tool {
	return agenticrc.Tool{
		Name: "testtool",
		Install: agenticrc.ToolInstall{
			URL:            "https://example.test/install.sh",
			Checksum:       strings.Repeat("a", 64),
			VersionCommand: "testtool --version",
		},
	}
}

// newTestService returns a Service over d and m whose tool updates and sidecar images succeed without doing anything.
func newTestService(d Docker, m Microsandbox) *Service {
	return New(Deps{
		Docker:        d,
		Microsandbox:  m,
		Tools:         builtinRegistry(),
		ToolUpdates:   &fakeToolUpdates{},
		SidecarImages: &fakeSidecarImages{},
		Watchdog:      &fakeWatchdog{},
		CommandLog:    &fakeCommandLog{},
	})
}

// newPlan returns a Plan running c on its runtime's runner from svc, as Resolve would, with the tool's host files set
// up and the run temp dir under a test dir.
func newPlan(t *testing.T, svc *Service, c runConfig) *Plan {
	t.Helper()
	t.Setenv("TMPDIR", t.TempDir())
	require.NoError(t, setupToolState(c.Tool, c.Homes.Tool))
	backend := precedence.ProxyBackend(precedence.ProxyInput{}, c.RC)
	r, err := svc.runner(c.Runtime.Name, backend)
	require.NoError(t, err)
	return &Plan{
		runner: r,
		config: c,
	}
}

// newUpdatingService returns a Docker-only Service offering tool updates through u.
func newUpdatingService(d Docker, u ToolUpdates) *Service {
	svc := newTestService(d, nil)
	svc.toolUpdates = u
	return svc
}

// newTestDockerRunner returns a dockerRunner over d whose sidecar images succeed without doing anything.
func newTestDockerRunner(d Docker) dockerRunner {
	return dockerRunner{docker: d, sidecarImages: &fakeSidecarImages{}}
}

// newProxyRunSpec returns a RunSpec with the proxy in mode and a temp tool home for its log.
func newProxyRunSpec(t *testing.T, mode sandbox.EgressMode) sandbox.RunSpec {
	t.Helper()
	return sandbox.RunSpec{ToolHome: t.TempDir(), Egress: sandbox.EgressPolicy{Mode: mode}}
}

// msbRequest returns a microsandbox Request with flags whose config, when set edits it, comes from one project layer.
func msbRequest(flags Flags, set func(*agenticrc.Config)) Request {
	return layeredRequest(sandbox.RuntimeMicrosandbox, flags, set)
}

// dockerRequest is msbRequest for the default runtime, Docker.
func dockerRequest(flags Flags, set func(*agenticrc.Config)) Request {
	return layeredRequest("", flags, set)
}

// layeredRequest returns a Request on runtime with flags whose config, when set edits it, comes from one project layer.
func layeredRequest(runtime sandbox.Runtime, flags Flags, set func(*agenticrc.Config)) Request {
	flags.Runtime = runtime
	rc := &agenticrc.Config{}
	req := Request{Project: agenticrc.Project{Config: rc}, Flags: flags}
	if set != nil {
		set(rc)
		req.Project.Layers = []agenticrc.Layer{{Path: "/example.test/project/.agenticrc.toml", Config: rc}}
	}
	return req
}

// inspectImageID returns an InspectImage func reporting every image with ID abc123.
func inspectImageID() func(string) (*docker.ImageInfo, error) {
	return func(name string) (*docker.ImageInfo, error) {
		return &docker.ImageInfo{Image: name, ID: "abc123"}, nil
	}
}

// stubRunImage makes m's Run record the image it runs; empty means it didn't run.
func stubRunImage(m *microsandboxtest.Fake) *string {
	var image string
	m.RunFn = func(rs sandbox.RunSpec) error {
		image = rs.Image
		return nil
	}
	return &image
}

// fakePrompter implements Prompter, recording what it was asked; it approves unless its Approver refuses, and declines
// tool updates.
type fakePrompter struct {
	agentichometest.Approver

	updatesOffered []string
}

func (f *fakePrompter) OfferToolUpdate(tool, _, _ string) bool {
	f.updatesOffered = append(f.updatesOffered, tool)
	return false
}

// symlinkWorkspace is a cwd with real/, link -> real and escape -> outside.
type symlinkWorkspace struct {
	dir     string
	real    string
	outside string
}

// findMountTarget returns the one mount at target, failing the test if there isn't exactly one.
func findMountTarget(t *testing.T, mounts []sandbox.Mount, target string) sandbox.Mount {
	t.Helper()
	var matches []sandbox.Mount
	for _, m := range mounts {
		if m.Target == target {
			matches = append(matches, m)
		}
	}
	require.Len(t, matches, 1, "expected exactly one mount at %s, got %v", target, mounts)
	return matches[0]
}

// appendFile appends content to the file at path, simulating a tool writing notes below the agentic-managed block at runtime.
func appendFile(path, content string) error {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o640)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()

	_, err = f.WriteString(content)
	return err
}

// credentialLayer returns a config layer declaring one generic credential reading secret.
func credentialLayer(t *testing.T, secret string) agenticrc.Layer {
	t.Helper()
	rc := &agenticrc.Config{}
	rc.Run.Proxy.Credentials = []agenticrc.Credential{
		{Hosts: []string{"api.example.test"}, Header: "X-Api-Key", Env: []string{"EXAMPLE_API_KEY"}, Secret: secret},
	}
	return agenticrc.Layer{Path: filepath.Join(t.TempDir(), ".agenticrc.toml"), Config: rc}
}

// approveSettings records layer's run settings as approved in toolHome's state.json.
func approveSettings(t *testing.T, layer agenticrc.Layer, toolHome string) {
	t.Helper()
	cfg, err := agentichome.LoadState(toolHome)
	require.NoError(t, err)

	records := layer.RecordsAfterApproval(nil, agenticrc.PhaseRun)
	require.NoError(t, cfg.SaveApprovals(layer.Path, records, toolHome))
}

// newResolveRequest returns a Request for claude in a fresh home and cwd, without an image name.
func newResolveRequest(t *testing.T) Request {
	t.Helper()
	return Request{
		Target:  Target{ToolName: "claude"},
		Tool:    toolConfig("claude"),
		Project: agenticrc.Project{WorkDir: t.TempDir(), Config: &agenticrc.Config{}},
		Flags:   Flags{ToolHome: t.TempDir()},
	}
}

// newCredentialRequest returns newResolveRequest with one proxy credential declared, reading a test-secret file.
func newCredentialRequest(t *testing.T) Request {
	t.Helper()
	req := newResolveRequest(t)
	secret := filepath.Join(t.TempDir(), "token")
	require.NoError(t, os.WriteFile(secret, []byte("test-secret\n"), 0o600))
	layer := credentialLayer(t, secret)
	req.Project.Layers = []agenticrc.Layer{layer}
	req.Project.Config.Run.Proxy.Credentials = layer.Config.Run.Proxy.Credentials
	return req
}

// newRegistryRequest returns a request with a registry login whose secret is missing.
func newRegistryRequest(t *testing.T) Request {
	t.Helper()
	req := newCredentialRequest(t)
	req.Project.Config.Run.Proxy.Credentials[0] = agenticrc.Credential{
		Preset:   agenticrc.PresetDockerRegistry,
		Host:     "registry.example.test",
		Username: "robot$test",
		Secret:   "/missing/secret",
	}

	return req
}

// chdirSymlinkWorkspace makes a fresh symlinkWorkspace the cwd.
func chdirSymlinkWorkspace(t *testing.T) symlinkWorkspace {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on windows")
	}

	dir, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	outside, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	t.Chdir(dir)

	realDir := filepath.Join(dir, "real")
	require.NoError(t, os.MkdirAll(filepath.Join(realDir, "sub"), 0o700))
	require.NoError(t, os.Symlink(realDir, filepath.Join(dir, "link")))
	require.NoError(t, os.Symlink(outside, filepath.Join(dir, "escape")))
	return symlinkWorkspace{dir: dir, real: realDir, outside: outside}
}

// stubUnresolvablePath returns a path through a link inside a dir agentic can't search, like /proc/1/root for a non-root user.
func stubUnresolvablePath(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs unix permissions that bind the current user")
	}

	locked := filepath.Join(t.TempDir(), "locked")
	require.NoError(t, os.Mkdir(locked, 0o700))
	require.NoError(t, os.Symlink("/", filepath.Join(locked, "root")))
	require.NoError(t, os.Chmod(locked, 0))
	t.Cleanup(func() { _ = os.Chmod(locked, 0o700) })
	return filepath.Join(locked, "root", "home")
}

// newSyncingService returns a Service over d whose marketplace sync is sync.
func newSyncingService(d Docker, sync func([]marketplace.Entry, func(marketplace.Entry) string) ([]marketplace.Result, error)) *Service {
	svc := newTestService(d, nil)
	svc.syncMarketplaces = sync
	return svc
}

// approvedProject returns project approved for a run in a throwaway tool home.
func approvedProject(t *testing.T, project agenticrc.Project) agentichome.Approved {
	t.Helper()
	approved, err := agentichome.CheckSettings(project, t.TempDir(), agenticrc.PhaseRun, &fakePrompter{})
	require.NoError(t, err)
	return approved
}

// writeProxyLog writes lines as a proxy access log in a temp dir and returns its path.
func writeProxyLog(t *testing.T, lines ...string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "proxy_abc.jsonl")
	require.NoError(t, os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600))
	return path
}

// hostCount returns a count of hits entries for one host.
func hostCount(host string, hits int) proxy.HostCount {
	stored := proxy.HostHits{
		Host: host,
		Hits: hits,
	}

	return proxy.HostCount{
		Hosts: []proxy.HostHits{stored},
		Count: hits,
	}
}

// writeRunLog writes name's log dir, with a proxy log if there are lines.
func writeRunLog(t *testing.T, toolHome, name string, start time.Time, lines ...string) string {
	t.Helper()
	dir := logging.Dir(toolHome, name, start)
	require.NoError(t, os.MkdirAll(dir, 0o750))

	path := filepath.Join(dir, proxy.LogFileName)
	if len(lines) > 0 {
		require.NoError(t, os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600))
	}

	return path
}

// assertGolden compares got to testdata/name, or rewrites the file with -update.
func assertGolden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if *update {
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
		require.NoError(t, os.WriteFile(path, []byte(got), 0o600))
	}

	want, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, string(want), got)
}

// stubRunTempDir points the OS temp dir at a test dir and creates testRunID's run temp dir in it.
func stubRunTempDir(t *testing.T) {
	t.Helper()
	t.Setenv("TMPDIR", t.TempDir())
	require.NoError(t, sandbox.CreateRunTempDir(testRunID))
}

// newTestRunConfig returns a claude runConfig on Docker with an empty config and a temp tool home.
func newTestRunConfig(t *testing.T) runConfig {
	t.Helper()
	return runConfig{
		Target: Target{
			ToolName:  "claude",
			ImageName: "agentic-claude",
		},
		Tool: toolConfig("claude"),
		RC:   &agenticrc.Config{},
		Homes: homes{
			Tool:      t.TempDir(),
			Container: "/home/agent",
		},
	}
}

// resolvedConfig resolves flags and rc for claude through svc, as Resolve does.
func resolvedConfig(t *testing.T, svc *Service, target Target, flags Flags, rc *agenticrc.Config) runConfig {
	t.Helper()
	req := Request{
		Target: target,
		Tool:   toolConfig("claude"),
		Flags:  flags,
	}
	c, err := resolveWith(t, svc, req, rc)
	require.NoError(t, err)
	return c
}

// resolveWith resolves req against rc through svc on the runner rc picks, as Resolve does.
func resolveWith(t *testing.T, svc *Service, req Request, rc *agenticrc.Config) (runConfig, error) {
	t.Helper()
	choice := chooseRuntime(req.Flags, rc)
	r, err := svc.runner(choice.name, choice.backend)
	require.NoError(t, err)
	return svc.resolveRun(req, rc, choice, r)
}

// busyPort returns a loopback port a listener holds until the test ends.
func busyPort(t *testing.T) uint16 {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { listener.Close() }) //nolint:errcheck
	return uint16(listener.Addr().(*net.TCPAddr).Port)
}

// freePort returns a loopback port nothing listens on.
func freePort(t *testing.T) uint16 {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	port := uint16(listener.Addr().(*net.TCPAddr).Port)
	require.NoError(t, listener.Close())
	return port
}

// parseMounts parses specs as tool mounts, with $CONTAINER_HOME as /home/agent.
func parseMounts(t *testing.T, toolHome string, specs ...string) []sandbox.Mount {
	t.Helper()
	mounts := make([]sandbox.Mount, 0, len(specs))
	for _, spec := range specs {
		m, err := sandbox.ParseMount(spec, toolHome, "/home/agent")
		require.NoError(t, err)
		mounts = append(mounts, m)
	}
	return mounts
}

// marketplaceRun returns a claude run in toolHome reading rc, for syncToolMarketplaces.
func marketplaceRun(t *testing.T, toolHome string, rc *agenticrc.Config) runConfig {
	t.Helper()
	marketplaces, err := precedence.Marketplaces(nil, rc, "claude")
	require.NoError(t, err)
	return runConfig{
		Target:       Target{ToolName: "claude"},
		Tool:         toolConfig("claude"),
		RC:           rc,
		Homes:        homes{Tool: toolHome},
		Marketplaces: marketplaces,
	}
}

// builtinRegistry returns a registry of the built-in tools.
func builtinRegistry() *tools.Registry {
	builtinTools := builtin.Tools()
	return tools.NewRegistry(builtinTools...)
}

// writePackageJSON makes dir a Node package, creating it if needed.
func writePackageJSON(t *testing.T, dir string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(dir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "package.json"), []byte("{}"), 0o600))
}

// testResolved returns one resolved credential with the env vars env.
func testResolved(env ...string) []credentials.Resolved {
	return []credentials.Resolved{{
		Credential: sandbox.Credential{
			Name:    env[0],
			Aliases: env[1:],
		},
	}}
}

// blockWorkspace lists dir in toolHome's agentic.json and returns the path of that file.
func blockWorkspace(t *testing.T, toolHome, dir string) string {
	t.Helper()
	config := agentichome.Config{BlockedWorkspaces: []string{dir}}
	data, err := json.Marshal(config)
	require.NoError(t, err)

	path := agentichome.ConfigFile(toolHome)
	require.NoError(t, os.WriteFile(path, data, 0o600))
	return path
}
