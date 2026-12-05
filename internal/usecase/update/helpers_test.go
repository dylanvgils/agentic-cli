package update

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agentichome"
	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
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
	opts   []tools.BuildOptions
}

// newTestService returns a Service over d and u with a temp data dir.
func newTestService(t *testing.T, d Docker, u Upstream) *Service {
	t.Helper()
	return New(d, u, t.TempDir())
}

// stubBuilds makes d's BuildTool record each build and return err.
func stubBuilds(d *dockertest.Fake, err error) *builds {
	b := &builds{}
	d.BuildToolFn = func(_, image string, opts tools.BuildOptions) error {
		b.images = append(b.images, image)
		b.opts = append(b.opts, opts)
		return err
	}
	return b
}

// fakeApprover approves unless approveSettings is set.
type fakeApprover struct {
	approveSettings func(layer agenticrc.Layer, changed []agenticrc.GuardedSetting) error
}

func (f *fakeApprover) ApproveSettings(layer agenticrc.Layer, changed []agenticrc.GuardedSetting) error {
	if f.approveSettings == nil {
		return nil
	}
	return f.approveSettings(layer, changed)
}

// refusingApprover refuses every setting change.
func refusingApprover() *fakeApprover {
	return &fakeApprover{approveSettings: func(agenticrc.Layer, []agenticrc.GuardedSetting) error {
		return errors.New("settings not approved")
	}}
}

// customInstallLayer returns a config file with an unapproved custom install.
func customInstallLayer(t *testing.T) agenticrc.Layer {
	t.Helper()
	rc := &agenticrc.Config{}
	rc.Build.CustomInstalls = []agenticrc.CustomInstall{{Name: "helm", Run: []string{"true"}}}
	return agenticrc.Layer{Path: filepath.Join(t.TempDir(), ".agenticrc.toml"), Config: rc}
}
