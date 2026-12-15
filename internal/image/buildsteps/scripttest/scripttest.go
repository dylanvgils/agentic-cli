// Package scripttest runs embedded scripts in tests.
package scripttest

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/image/buildsteps"
	"github.com/stretchr/testify/require"
)

// Script is Text rendered with Vars, then Probe, run with only Env and Stdin.
type Script struct {
	Text  string
	Vars  any
	Stdin string
	Probe string
	Env   []string
}

// Run runs s in bash in a temp dir; it returns stdout and stderr.
func Run(t *testing.T, s Script) (string, string) {
	t.Helper()
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash not available")
	}
	lines := buildsteps.RenderScript("test", s.Text, s.Vars)
	text := strings.Join(lines, "\n") + "\n" + s.Probe
	cmd := exec.Command("bash", "-euo", "pipefail", "-c", text) // NOSONAR - test helper, the host's bash is intended
	cmd.Dir = t.TempDir()
	cmd.Env = s.Env
	cmd.Stdin = strings.NewReader(s.Stdin)
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	require.NoError(t, cmd.Run(), stderr.String())

	return stdout.String(), stderr.String()
}

// StubCommand installs testdata/fake-<name>.sh as name in dir; it returns a PATH entry with dir first.
func StubCommand(t *testing.T, dir, name string) string {
	t.Helper()
	fakePath := filepath.Join("testdata", "fake-"+name+".sh")
	fake, err := os.ReadFile(fakePath)
	require.NoError(t, err)
	stubPath := filepath.Join(dir, name)
	require.NoError(t, os.MkdirAll(dir, 0o755))             //nolint:forbidigo,gosec // the stub's PATH dir
	require.NoError(t, os.WriteFile(stubPath, fake, 0o755)) //nolint:forbidigo,gosec // an executable stub

	return "PATH=" + dir + ":/usr/bin:/bin"
}
