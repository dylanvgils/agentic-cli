package build

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
)

// fakeDocker implements Docker; a nil field succeeds with a zero value.
type fakeDocker struct {
	buildTool   func(tool, image string, opts tools.BuildOptions) error
	pruneImages func() (string, error)
}

func (f *fakeDocker) BuildTool(tool, image string, opts tools.BuildOptions) error {
	if f.buildTool == nil {
		return nil
	}
	return f.buildTool(tool, image, opts)
}

func (f *fakeDocker) PruneImages() (string, error) {
	if f.pruneImages == nil {
		return "", nil
	}
	return f.pruneImages()
}

// stubBuilds makes d's BuildTool record each built tool and return err.
func stubBuilds(d *fakeDocker, err error) *[]string {
	built := &[]string{}
	d.buildTool = func(tool, _ string, _ tools.BuildOptions) error {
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

// fakePrompter implements Prompter; a nil approveSettings approves.
type fakePrompter struct {
	approveSettings func(layer agenticrc.Layer, changed []agenticrc.GuardedSetting) error
}

func (f *fakePrompter) ApproveSettings(layer agenticrc.Layer, changed []agenticrc.GuardedSetting) error {
	if f.approveSettings == nil {
		return nil
	}
	return f.approveSettings(layer, changed)
}

// refusingPrompter refuses every setting change.
func refusingPrompter() *fakePrompter {
	return &fakePrompter{approveSettings: func(agenticrc.Layer, []agenticrc.GuardedSetting) error {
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
