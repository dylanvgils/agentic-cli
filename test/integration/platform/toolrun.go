//go:build integration

package platform

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/BurntSushi/toml"
	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// waitScript signals the tool is up by writing its hostname, the container ID, to .ready, then keeps it running until
// .done exists.
const waitScript = "hostname > .ready.tmp && mv .ready.tmp .ready; while [ ! -f .done ]; do sleep 0.1; done"

// entrypointShimScript puts a fake {{tool}} running {{script}} first on the PATH, then runs the entrypoint, which execs it.
const entrypointShimScript = `mkdir -p /tmp/shim
cat > /tmp/shim/{{tool}} <<'EOF'
#!/bin/sh
# Skip the entrypoint's own tool calls, which pass args
[ $# -eq 0 ] || exit 0
{{script}}
EOF
chmod +x /tmp/shim/{{tool}}
PATH=/tmp/shim:$PATH exec /usr/local/bin/entrypoint.sh`

// credentialRule is a [[run.proxy.credentials]] entry.
type credentialRule struct {
	Preset   string   `toml:"preset,omitempty"`
	Host     string   `toml:"host,omitempty"`
	Username string   `toml:"username,omitempty"`
	Hosts    []string `toml:"hosts,omitempty"`
	Header   string   `toml:"header,omitempty"`
	Env      []string `toml:"env,omitempty"`
	Secret   string   `toml:"secret"`
}

// pathRule is a [[run.proxy.allowed_paths]] entry.
type pathRule struct {
	Host  string   `toml:"host"`
	Paths []string `toml:"paths"`
}

// proxyTable is the [run.proxy] table a run adds to rcContents.
type proxyTable struct {
	AllowedHosts []string         `toml:"allowed_hosts,omitempty"`
	Credentials  []credentialRule `toml:"credentials,omitempty"`
	AllowedPaths []pathRule       `toml:"allowed_paths,omitempty"`
	Integrations []string         `toml:"integrations,omitempty"`
}

// ToolRun builds an agentic run of a tool, the test tool unless set, in its own approved work dir once it adds config.
type ToolRun struct {
	t          *testing.T
	tool       string
	proxy      *proxyTable
	dirs       []string // sandbox_dirs
	storage    string   // sandbox_dirs_storage
	flags      []string
	pathDir    string // first on agentic's PATH
	entrypoint bool
	dir        string
	container  string
	logFile    string
}

// NewToolRun starts building a run in the shared work dir.
func NewToolRun(t *testing.T) *ToolRun {
	return &ToolRun{
		t:    t,
		tool: Tool,
	}
}

// ForTool runs the named tool instead of the test tool.
func (r *ToolRun) ForTool(name string) *ToolRun {
	r.tool = name
	return r
}

// Allowing adds hosts to the proxy allowlist.
func (r *ToolRun) Allowing(hosts ...string) *ToolRun {
	proxy := r.proxyRules()
	proxy.AllowedHosts = append(proxy.AllowedHosts, hosts...)
	return r
}

// WithCredential injects the secret at secretPath for host as X-Api-Key, with EXAMPLE_API_KEY holding the placeholder.
func (r *ToolRun) WithCredential(host, secretPath string) *ToolRun {
	proxy := r.proxyRules()
	proxy.Credentials = append(proxy.Credentials, credentialRule{
		Hosts:  []string{host},
		Header: "X-Api-Key",
		Env:    []string{"EXAMPLE_API_KEY"},
		Secret: secretPath,
	})
	return r
}

// WithRegistryLogin logs docker in to the registry host as username, with the password at secretPath.
func (r *ToolRun) WithRegistryLogin(host, username, secretPath string) *ToolRun {
	proxy := r.proxyRules()
	proxy.Credentials = append(proxy.Credentials, credentialRule{
		Preset:   agenticrc.PresetDockerRegistry,
		Host:     host,
		Username: username,
		Secret:   secretPath,
	})
	return r
}

// AllowingPaths limits host to paths.
func (r *ToolRun) AllowingPaths(host string, paths ...string) *ToolRun {
	proxy := r.proxyRules()
	proxy.AllowedPaths = append(proxy.AllowedPaths, pathRule{
		Host:  host,
		Paths: paths,
	})
	return r
}

// Integrating routes the named tools through the proxy.
func (r *ToolRun) Integrating(names ...string) *ToolRun {
	proxy := r.proxyRules()
	proxy.Integrations = append(proxy.Integrations, names...)
	return r
}

// WithProxy runs with --proxy.
func (r *ToolRun) WithProxy() *ToolRun {
	r.flags = append(r.flags, "--proxy")
	return r
}

// WithDind runs the docker layer's image with --dind, with room for the daemon.
func (r *ToolRun) WithDind() *ToolRun {
	r.flags = append(
		r.flags,
		"--dind",
		"--dind-pids-limit", sandbox.DefaultPidsLimit,
		"--dind-memory", sandbox.DefaultMemory,
	)
	return r.InNamespace(DockerNamespace)
}

// WithPathDir puts dir first on agentic's own PATH, to wrap a command it runs.
func (r *ToolRun) WithPathDir(dir string) *ToolRun {
	r.pathDir = dir
	return r
}

// WithProxyMonitor runs with --proxy-monitor.
func (r *ToolRun) WithProxyMonitor() *ToolRun {
	r.flags = append(r.flags, "--proxy-monitor")
	return r
}

// WithProxyBackend runs with --proxy-backend name.
func (r *ToolRun) WithProxyBackend(name string) *ToolRun {
	r.flags = append(r.flags, "--proxy-backend", name)
	return r
}

// WithDefaultMemory runs with agentic's default memory limit instead of the work dir's low one.
func (r *ToolRun) WithDefaultMemory() *ToolRun {
	r.flags = append(r.flags, "--memory", sandbox.DefaultMemory)
	return r
}

// InNamespace runs the tool's image in namespace instead of the work dir's.
func (r *ToolRun) InNamespace(namespace string) *ToolRun {
	r.flags = append(r.flags, "--namespace", namespace)
	return r
}

// WithVolume adds a --volume mount.
func (r *ToolRun) WithVolume(spec string) *ToolRun {
	r.flags = append(r.flags, "--volume", spec)
	return r
}

// WithCPUs sets the --cpus limit.
func (r *ToolRun) WithCPUs(cpus string) *ToolRun {
	r.flags = append(r.flags, "--cpus", cpus)
	return r
}

// WithSandboxDirs gives the sandbox its own copy of dirs with sandbox_dirs.
func (r *ToolRun) WithSandboxDirs(dirs ...string) *ToolRun {
	r.dirs = append(r.dirs, dirs...)
	return r
}

// OnDisk keeps the sandbox dirs on disks.
func (r *ToolRun) OnDisk() *ToolRun {
	r.storage = agenticrc.StorageDisk
	return r
}

// WithPort forwards a host port with --port.
func (r *ToolRun) WithPort(spec string) *ToolRun {
	r.flags = append(r.flags, "--port", spec)
	return r
}

// WithIntegrationFlag routes the named tools through the proxy with --proxy-integration.
func (r *ToolRun) WithIntegrationFlag(names ...string) *ToolRun {
	r.flags = append(r.flags, "--proxy-integration", strings.Join(names, ","))
	return r
}

// InMicrosandbox runs the tool in a microsandbox VM; only Run, RunTool and RunFailing support it, since Start finds the
// tool through docker.
func (r *ToolRun) InMicrosandbox() *ToolRun {
	r.flags = append(r.flags, "--runtime", runtimeMicrosandbox)
	return r
}

// ViaEntrypoint runs the script through the image entrypoint, which -- skips and which makes the tool trust the proxy CA.
func (r *ToolRun) ViaEntrypoint() *ToolRun {
	r.entrypoint = true
	return r
}

// Run runs script with sh inside the tool container and returns the combined output.
func (r *ToolRun) Run(script string) string {
	r.t.Helper()
	return r.runSucceeding(r.args(script))
}

// RunTool passes toolArgs to the tool through the image entrypoint and returns the combined output.
func (r *ToolRun) RunTool(toolArgs ...string) string {
	r.t.Helper()
	args := append(r.baseArgs(), r.tool)
	return r.runSucceeding(append(args, toolArgs...))
}

// RunFailing runs script like Run, but expects agentic to fail, and returns the combined output.
func (r *ToolRun) RunFailing(script string) string {
	r.t.Helper()
	out, err := r.exec(r.args(script))
	require.Error(r.t, err)
	return out
}

// During calls probe once the tool is up, then lets the tool exit and checks the run succeeded; for checks on the sidecars,
// which only live as long as the run.
func (r *ToolRun) During(probe func()) {
	r.t.Helper()
	cmd, out := r.Start()

	// Deferred, so the tool also exits when probe fails the test
	defer func() { assert.NoError(r.t, r.stop(cmd, out)) }()
	probe()
}

// Start starts the run and waits until the tool is up; the tool keeps running until stop.
func (r *ToolRun) Start() (*exec.Cmd, *bytes.Buffer) {
	r.t.Helper()
	ready := filepath.Join(r.workDir(), ".ready")
	_ = os.Remove(ready)
	_ = os.Remove(filepath.Join(r.dir, ".done"))
	before := proxyLogs(r.t)

	cmd := r.command(r.args(waitScript))
	out := &bytes.Buffer{}
	cmd.Stdout = out
	cmd.Stderr = out
	require.NoError(r.t, cmd.Start())

	started := assert.Eventually(r.t, func() bool {
		_, err := os.Stat(ready)
		return err == nil
	}, 2*time.Minute, 100*time.Millisecond, "tool never started")
	if !started {
		_ = r.stop(cmd, out)
		r.t.FailNow()
	}

	id, err := os.ReadFile(ready)
	require.NoError(r.t, err)
	name := Docker(r.t, "inspect", "--format", "{{.Name}}", strings.TrimSpace(string(id)))
	r.container = strings.TrimPrefix(name, "/")
	r.recordProxyLog(before)
	return cmd, out
}

// Launch starts the run without waiting for the tool; the caller ends it.
func (r *ToolRun) Launch() *exec.Cmd {
	r.t.Helper()
	cmd := r.command(r.args(waitScript))
	require.NoError(r.t, cmd.Start())
	r.t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	return cmd
}

// Dir returns the run's work dir on the host; call it after every option that adds config.
func (r *ToolRun) Dir() string {
	r.t.Helper()
	return r.workDir()
}

// Containers returns the names of a started run's tool container and its sidecars, running or not.
func (r *ToolRun) Containers() []string {
	r.t.Helper()
	return append([]string{r.container}, r.sidecars("--all")...)
}

// Proxy returns the name of a started run's running proxy sidecar.
func (r *ToolRun) Proxy() string {
	r.t.Helper()
	names := r.sidecars("--filter", "name=agentic-proxy-")
	require.Len(r.t, names, 1, "expected one running proxy")
	return names[0]
}

// ProxyLogFile returns the access log of the run's proxy, which the sidecar keeps writing until the run ends.
func (r *ToolRun) ProxyLogFile() string {
	r.t.Helper()
	require.NotEmpty(r.t, r.logFile, "run started no proxy")
	return r.logFile
}

// stop lets a started tool exit, logs the run's output and returns its error.
func (r *ToolRun) stop(cmd *exec.Cmd, out *bytes.Buffer) error {
	r.t.Helper()
	_ = os.WriteFile(filepath.Join(r.dir, ".done"), nil, 0o644)
	err := cmd.Wait()
	r.t.Logf("agentic %s\n%s", strings.Join(cmd.Args[1:], " "), out)
	return err
}

// runSucceeding runs agentic with args, requires it to succeed, records its proxy log and returns the combined output.
func (r *ToolRun) runSucceeding(args []string) string {
	r.t.Helper()
	before := proxyLogs(r.t)

	out, err := r.exec(args)
	require.NoError(r.t, err)
	r.recordProxyLog(before)
	return out
}

// exec runs agentic with args in the run's work dir, logs the output and returns it with agentic's error.
func (r *ToolRun) exec(args []string) (string, error) {
	r.t.Helper()
	out, err := r.command(args).CombinedOutput()
	r.t.Logf("agentic %s\n%s", strings.Join(args, " "), out)
	return string(out), err
}

// command returns agentic with args in the run's work dir, with the run's PATH.
func (r *ToolRun) command(args []string) *exec.Cmd {
	r.t.Helper()

	cmd := AgenticCmdIn(r.workDir(), args...)
	if r.pathDir != "" {
		cmd.Env = append(cmd.Env, "PATH="+r.pathDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	}

	return cmd
}

// recordProxyLog records the proxy log the run created, the one not in before; none means the run had no proxy.
func (r *ToolRun) recordProxyLog(before map[string]bool) {
	r.t.Helper()
	var created []string
	for path := range proxyLogs(r.t) {
		if !before[path] {
			created = append(created, path)
		}
	}

	require.LessOrEqual(r.t, len(created), 1, "run created several proxy logs: %v", created)
	if len(created) == 1 {
		r.logFile = created[0]
	}
}

// sidecars returns the names of the containers owned by the run's tool container that docker ps lists with the extra args.
func (r *ToolRun) sidecars(args ...string) []string {
	r.t.Helper()
	args = append([]string{"ps", "--filter", "label=" + labelOwner + "=" + r.container, "--format", "{{.Names}}"}, args...)
	return strings.Fields(Docker(r.t, args...))
}

// args returns the agentic run args running script with sh in the tool, through the entrypoint if asked.
func (r *ToolRun) args(script string) []string {
	if r.entrypoint {
		script = entrypointScript(r.tool, script)
	}
	return append(r.baseArgs(), r.tool, "--", "sh", "-c", script)
}

// baseArgs returns the agentic run args before the tool name.
func (r *ToolRun) baseArgs() []string {
	return append([]string{"run", "--trust-dir"}, r.flags...)
}

// workDir returns the run's work dir: the shared one without extra config, else a temp dir with an approved .agenticrc.toml.
func (r *ToolRun) workDir() string {
	r.t.Helper()
	if r.dir != "" {
		return r.dir
	}
	if r.proxy == nil && len(r.dirs) == 0 {
		r.dir = workDir
		return r.dir
	}

	dir := TempDirIn(r.t, rootDir)
	rcPath := filepath.Join(dir, ".agenticrc.toml")
	require.NoError(r.t, os.WriteFile(rcPath, r.rc(), 0o644))
	require.NoError(r.t, approveSettings(rcPath))
	r.dir = dir
	return r.dir
}

// rc returns rcContents with the run's proxy table and sandbox dirs added.
func (r *ToolRun) rc() []byte {
	r.t.Helper()
	var rc map[string]any
	_, err := toml.Decode(rcContents, &rc)
	require.NoError(r.t, err)
	run := rc["run"].(map[string]any)
	if r.proxy != nil {
		run["proxy"] = r.proxy
	}
	if len(r.dirs) > 0 {
		run["sandbox_dirs"] = r.dirs
	}
	if r.storage != "" {
		run["sandbox_dirs_storage"] = r.storage
	}

	var out bytes.Buffer
	require.NoError(r.t, toml.NewEncoder(&out).Encode(rc))
	return out.Bytes()
}

// proxyRules returns the run's [run.proxy] table, creating it on first use.
func (r *ToolRun) proxyRules() *proxyTable {
	if r.proxy == nil {
		r.proxy = &proxyTable{}
	}
	return r.proxy
}

// proxyLogs returns the paths of the proxy access logs under the test AGENTIC_HOME.
func proxyLogs(t *testing.T) map[string]bool {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(agenticHome, "logs", "*", "proxy.jsonl"))
	require.NoError(t, err)

	logs := make(map[string]bool, len(paths))
	for _, path := range paths {
		logs[path] = true
	}
	return logs
}

// entrypointScript runs the image entrypoint with a tool shim that runs script.
func entrypointScript(tool, script string) string {
	return strings.NewReplacer("{{tool}}", tool, "{{script}}", script).Replace(entrypointShimScript)
}
