package update

import (
	"github.com/dylanvgils/agentic-cli/internal/config/agentichome/agentichometest"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agentichome"
	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/image/layers"
	"github.com/dylanvgils/agentic-cli/internal/image/toolimage"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/image/tools/builtin"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker/dockertest"
	"github.com/stretchr/testify/require"
)

// fakeUpstream implements Upstream, returning latest, newer and ok and counting the calls.
type fakeUpstream struct {
	latest string
	newer  bool
	ok     bool
	calls  int
}

func (f *fakeUpstream) LatestToolVersion(string, string) (string, bool, bool) {
	f.calls++
	return f.latest, f.newer, f.ok
}

// storeCustomInstalls saves installs to the custom installs store under home and returns their hash.
func storeCustomInstalls(t *testing.T, home string, installs ...agenticrc.CustomInstall) string {
	t.Helper()
	require.NoError(t, agentichome.SaveCustomInstalls(home, installs))
	return agentichome.CustomInstallsHash(installs)
}

// builds records the BuildTool calls a dockertest.Fake gets.
type builds struct {
	images []string
	opts   []toolimage.BuildOptions
}

// newTestService returns a Service over d and u with a temp data dir.
func newTestService(t *testing.T, d Docker, u Upstream) *Service {
	t.Helper()
	return New(d, u, builtinRegistry(), layers.Builtin(), t.TempDir())
}

// stubBuilds makes d's BuildTool record each build and return err.
func stubBuilds(d *dockertest.Fake, err error) *builds {
	b := &builds{}
	d.BuildToolFn = func(_, image string, opts toolimage.BuildOptions) error {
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

// builtinRegistry returns a registry of the built-in tools.
func builtinRegistry() *tools.Registry {
	builtinTools := builtin.Tools()
	return tools.NewRegistry(builtinTools...)
}
