package update

import (
	"errors"
	"strings"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agentichome"
	"github.com/dylanvgils/agentic-cli/internal/config/agentichome/agentichometest"
	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/image/layers"
	"github.com/dylanvgils/agentic-cli/internal/image/toolimage"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/image/tools/builtin"
	"github.com/dylanvgils/agentic-cli/internal/infra/version"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker/dockertest"
	"github.com/stretchr/testify/require"
)

// fakeUpstream implements Upstream, counting calls; an empty latest fails.
type fakeUpstream struct {
	latest string
	calls  int
}

func (f *fakeUpstream) Latest(version.Source) (string, error) {
	f.calls++
	if f.latest == "" {
		return "", errors.New("test: no latest version")
	}
	return f.latest, nil
}

// storeCustomInstalls saves installs to the custom installs store under home and returns their hash.
func storeCustomInstalls(t *testing.T, home string, installs ...agenticrc.CustomInstall) string {
	t.Helper()
	require.NoError(t, agentichome.SaveCustomInstalls(home, installs))
	return agentichome.CustomInstallsHash(installs)
}

// builds records the BuildTool calls a dockertest.Fake gets.
type builds struct {
	tools  []tools.Tool
	images []string
	opts   []toolimage.BuildOptions
}

// newTestService returns a Service over d and u with a temp data dir.
func newTestService(t *testing.T, d Docker, u Upstream) *Service {
	t.Helper()
	return New(d, u, &fakePreloader{}, builtinRegistry(), layers.Builtin(), t.TempDir())
}

// stubBuilds makes d's BuildTool record each build and return err.
func stubBuilds(d *dockertest.Fake, err error) *builds {
	b := &builds{}
	d.BuildToolFn = func(tool tools.Tool, image string, opts toolimage.BuildOptions) error {
		b.tools = append(b.tools, tool)
		b.images = append(b.images, image)
		b.opts = append(b.opts, opts)
		return err
	}
	return b
}

// fakePrompter approves every setting and answers tool update offers with accept, recording each offer.
type fakePrompter struct {
	agentichometest.Approver

	accept  bool
	offered []string
}

func (f *fakePrompter) OfferToolUpdate(tool, installed, latest string) bool {
	f.offered = append(f.offered, tool+" "+installed+" -> "+latest)
	return f.accept
}

// emptyProject returns a project with an empty config.
func emptyProject() agenticrc.Project {
	return agenticrc.Project{Config: &agenticrc.Config{}}
}

// claudeTarget returns the target rebuilding agentic-claude with opts.
func claudeTarget(opts toolimage.BuildOptions) Target {
	return Target{
		Tool:  claudeTool(),
		Image: "agentic-claude",
		Opts:  opts,
	}
}

// claudeTool returns the built-in claude.
func claudeTool() tools.Tool {
	registry := builtinRegistry()
	t, _ := registry.Builtin("claude")
	return t
}

// builtinRegistry returns a registry of the built-in tools.
func builtinRegistry() *tools.Registry {
	builtinTools := builtin.Tools()
	return tools.NewRegistry(builtinTools...)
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

// fakePreloader records the images it is asked to preload.
type fakePreloader struct {
	images []string
}

func (f *fakePreloader) Preload(images []string) {
	f.images = append(f.images, images...)
}
