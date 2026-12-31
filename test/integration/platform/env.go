//go:build integration

// Package platform sets up the shared env the integration tests run the agentic binary in, against a real Docker daemon,
// and the builders they drive it with.
package platform

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/dylanvgils/agentic-cli/internal/config/agentichome"
	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
)

// rcContents isolates the work dir from the repo's and user's .agenticrc.toml; netcat is for the network tests.
var rcContents = fmt.Sprintf(`root = true
namespace = %q

[build]
apt_packages = ["netcat-openbsd"]

[run]
check_updates = false
pids_limit = %q
memory = %q
cpus = %q
`, Namespace, PidsLimit, Memory, CPUs)

var (
	// rootDir holds every host file the tests create, under the repo so a sidecar daemon can bind-mount them.
	rootDir string

	// agenticBin is the binary built from this checkout.
	agenticBin string

	// fakeUpstreamBin is the fake upstream FakeResource.ServingUpstream runs.
	fakeUpstreamBin string

	// fakeRegistryBin is the fake registry FakeResource.ServingRegistry runs.
	fakeRegistryBin string

	// workDir is the cwd for every agentic call; mounted as the tool's /workspace.
	workDir string

	// agenticHome is the AGENTIC_HOME for every agentic call.
	agenticHome string

	// tmpDir is the TMPDIR for every agentic call, since it bind-mounts generated files from there.
	tmpDir string

	// runID labels this package run's fakes, so its cleanup spares the parallel packages' ones.
	runID string
)

// AgenticCmd returns an agentic command running in the shared work dir with the test AGENTIC_HOME and TMPDIR.
func AgenticCmd(args ...string) *exec.Cmd {
	return AgenticCmdIn(workDir, args...)
}

// AgenticCmdIn is AgenticCmd running in dir.
func AgenticCmdIn(dir string, args ...string) *exec.Cmd {
	cmd := exec.Command(agenticBin, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "AGENTIC_HOME="+agenticHome, "TMPDIR="+tmpDir)
	return cmd
}

// RootDir returns the dir holding every host file the tests create; put bind-mount sources under it.
func RootDir() string {
	return rootDir
}

// AgenticHome returns the AGENTIC_HOME of every agentic call.
func AgenticHome() string {
	return agenticHome
}

// TmpDir returns the TMPDIR of every agentic call.
func TmpDir() string {
	return tmpDir
}

// WorkDir returns the shared work dir, mounted as the tool's /workspace.
func WorkDir() string {
	return workDir
}

// SkipWithoutInternet skips t unless host:443 answers a direct dial, as the proxy dials around the host's HTTPS_PROXY.
func SkipWithoutInternet(t *testing.T, host string) {
	t.Helper()
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, "443"), 5*time.Second)
	if err != nil {
		t.Skipf("no direct internet access: %v", err)
	}
	_ = conn.Close()
}

// ApproveSettings records the guarded settings in the .agenticrc.toml at rcPath as approved, as the settings prompt would.
func ApproveSettings(rcPath string) error {
	project, err := agenticrc.Load(filepath.Dir(rcPath))
	if err != nil {
		return err
	}
	cfg, err := agentichome.LoadState(agenticHome)
	if err != nil {
		return err
	}

	for _, layer := range project.Layers {
		if layer.Path == rcPath {
			buildRecords := layer.RecordsAfterApproval(nil, agenticrc.PhaseBuild)
			records := layer.RecordsAfterApproval(buildRecords, agenticrc.PhaseRun)
			return cfg.SaveApprovals(layer.Path, records, agenticHome)
		}
	}
	return nil
}
