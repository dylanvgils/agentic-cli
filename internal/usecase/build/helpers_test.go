package build

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker/dockertest"
)

// stubBuilds makes d's BuildTool record each built tool and return err.
func stubBuilds(d *dockertest.Fake, err error) *[]string {
	built := &[]string{}
	d.BuildToolFn = func(tool, _ string, _ tools.BuildOptions) error {
		*built = append(*built, tool)
		return err
	}
	return built
}

// newPlan returns a Plan building names in the agentic namespace with opts.
func newPlan(opts tools.BuildOptions, names ...string) Plan {
	targets := make([]Target, len(names))
	for i, name := range names {
		targets[i] = Target{Name: name, Image: "agentic-" + name}
	}
	return Plan{Targets: targets, Opts: opts}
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
