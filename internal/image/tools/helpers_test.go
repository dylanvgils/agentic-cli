package tools

import (
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	df "github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
	"github.com/dylanvgils/agentic-cli/internal/image/tool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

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

// fetchingRegistry returns a registry of claude with src as LatestVersion.
func fetchingRegistry(src tool.LatestVersion) *tool.Registry {
	claude := testTool("claude")
	claude.Build.LatestVersion = src
	return tool.NewRegistry(claude)
}

// recordingTransport answers with body or err and records the URLs.
type recordingTransport struct {
	body string
	err  error
	urls []string
}

func (r *recordingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	r.urls = append(r.urls, req.URL.String())
	if r.err != nil {
		return nil, r.err
	}
	body := io.NopCloser(strings.NewReader(r.body))
	return &http.Response{
		StatusCode: http.StatusOK,
		Body:       body,
		Request:    req,
	}, nil
}

// testTool returns a tool named name with a minimal install and version check.
func testTool(name string) tool.Tool {
	return tool.Tool{
		Name: name,
		Build: tool.Build{
			Install: tool.Install{
				URL:      "https://example.test/install.sh",
				Checksum: "test-checksum",
			},
			VersionCommand: name + " --version",
		},
	}
}

// heredocBody returns the file h writes, without the COPY line and the EOF marker.
func heredocBody(h df.Heredoc) string {
	rendered := h.Render()
	_, body, _ := strings.Cut(rendered, "\n")

	return strings.TrimSuffix(body, "EOF")
}

// printVars is a runScript probe that prints NAME=value for each var.
func printVars(names ...string) string {
	return `for name in ` + strings.Join(names, " ") + `; do echo "$name=${!name:-}"; done`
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
