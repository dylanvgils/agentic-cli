package tools

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	df "github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
	"github.com/dylanvgils/agentic-cli/internal/image/marketplace"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// scriptRun is one runScript call: the embedded script, its vars, then probe, with only env set and stdin piped in.
type scriptRun struct {
	name  string
	vars  any
	stdin string
	probe string
	env   []string
}

func Test_createContainerUser(t *testing.T) {
	// Act
	result := df.File{Stages: []df.Stage{
		df.NewStage(df.From{Image: "scratch"}).Add(createContainerUser("myuser")...).Build(),
	}}.Render()

	// Assert
	assert.Contains(t, result, "ARG HOST_UID=1000")
	assert.Contains(t, result, "ARG HOST_GID=1000")
	assert.Contains(t, result, "groupadd -g ${HOST_GID} --non-unique myuser")
	assert.Contains(t, result, "useradd -l -u ${HOST_UID} -g ${HOST_GID} -m -s /bin/bash --non-unique myuser")
	assert.Contains(t, result, "getent passwd ${HOST_UID}")
	assert.Contains(t, result, `"myuser"`)
}

func Test_cacheBustInstructions(t *testing.T) {
	// Act
	result := df.File{Stages: []df.Stage{
		df.NewStage(df.From{Image: "scratch"}).Add(cacheBustInstructions()...).Build(),
	}}.Render()

	// Assert
	assert.Contains(t, result, "ARG CACHEBUST")
	assert.Contains(t, result, `RUN : "${CACHEBUST}"`)
}

func Test_aptInstallRun_rendersUpdateInstallCleanup(t *testing.T) {
	// Arrange
	pkgs := []string{"curl", "wget"}

	// Act
	run := aptInstallRun(pkgs)
	result := df.File{Stages: []df.Stage{
		df.NewStage(df.From{Image: "scratch"}).Add(run).Build(),
	}}.Render()

	// Assert
	assert.Contains(t, result, "apt-get update -yq")
	assert.Contains(t, result, "apt-get install -yq --no-install-recommends")
	assert.Contains(t, result, "curl")
	assert.Contains(t, result, "wget")
	assert.Contains(t, result, "rm -rf /var/lib/apt/lists/*")
}

func renderStage(stage df.Stage) string {
	return df.File{Stages: []df.Stage{stage}}.Render()
}

// stubLatestVersion replaces tool's Build.LatestVersion fetcher for the duration of the test.
func stubLatestVersion(t *testing.T, tool string, fn func(*http.Client) (string, error)) {
	t.Helper()
	orig := Configs[tool]
	cfg := orig
	cfg.Build.LatestVersion = fn
	Configs[tool] = cfg
	t.Cleanup(func() { Configs[tool] = orig })
}

// serveUpstream starts a server answering every request with status and body, closed on cleanup, and returns its URL.
func serveUpstream(t *testing.T, status int, body string) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		fmt.Fprint(w, body)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func Test_marketplaceMount(t *testing.T) {
	// Arrange
	url := "git@example.com:acme/marketplace.git"
	dirName := marketplace.CloneDirName(url)

	// Act
	spec := marketplaceMount("acme", url)

	// Assert
	assert.Equal(t, "$TOOL_HOME/marketplaces/"+dirName+":$CONTAINER_HOME/marketplaces/acme:ro", spec)
}

// heredocBody returns the file h writes, without the COPY line and the EOF marker.
func heredocBody(h df.Heredoc) string {
	rendered := h.Render()
	_, body, _ := strings.Cut(rendered, "\n")

	return strings.TrimSuffix(body, "EOF")
}

// runScript runs run's script, rendered with its vars, in bash in a temp dir with only its env and stdin, then its probe;
// it returns stdout and stderr.
func runScript(t *testing.T, run scriptRun) (string, string) {
	t.Helper()
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash not available")
	}
	script := strings.Join(renderScript(run.name, run.vars), "\n") + "\n" + run.probe
	cmd := exec.Command("bash", "-euo", "pipefail", "-c", script)
	cmd.Dir = t.TempDir()
	cmd.Env = run.env
	cmd.Stdin = strings.NewReader(run.stdin)
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	require.NoError(t, cmd.Run(), stderr.String())

	return stdout.String(), stderr.String()
}

// printVars is a runScript probe that prints NAME=value for each var.
func printVars(names ...string) string {
	return `for name in ` + strings.Join(names, " ") + `; do echo "$name=${!name:-}"; done`
}

// stubCommand installs testdata/fake-<name>.sh as name in dir and returns a PATH env entry with dir first.
func stubCommand(t *testing.T, dir, name string) string {
	t.Helper()
	fake, err := os.ReadFile(filepath.Join("testdata", "fake-"+name+".sh"))
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(dir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, name), fake, 0o755))

	return "PATH=" + dir + ":/usr/bin:/bin"
}

// readFile returns path's content.
func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)

	return string(data)
}

// resetFiles removes paths a previous subtest left behind.
func resetFiles(t *testing.T, paths ...string) {
	t.Helper()
	for _, path := range paths {
		require.NoError(t, os.RemoveAll(path))
	}
}
