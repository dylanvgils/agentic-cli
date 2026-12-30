package build

import (
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/image/toolimage"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/image/tools/builtin"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker/dockertest"
)

// stubBuilds makes d's BuildTool record each built tool and return err.
func stubBuilds(d *dockertest.Fake, err error) *[]string {
	built := &[]string{}
	d.BuildToolFn = func(tool tools.Tool, _ string, _ toolimage.BuildOptions) error {
		*built = append(*built, tool.Name)
		return err
	}
	return built
}

// newPlan returns a Plan building names in the agentic namespace with opts.
func newPlan(opts toolimage.BuildOptions, names ...string) Plan {
	targets := make([]Target, len(names))
	for i, name := range names {
		targets[i] = Target{Tool: builtinTool(name), Image: "agentic-" + name}
	}
	return Plan{Targets: targets, Opts: opts}
}

// builtinTool returns the built-in tool named name.
func builtinTool(name string) tools.Tool {
	registry := builtinRegistry()
	t, _ := registry.Builtin(name)
	return t
}

// builtinRegistry returns a registry of the built-in tools.
func builtinRegistry() *tools.Registry {
	builtinTools := builtin.Tools()
	return tools.NewRegistry(builtinTools...)
}

// projectTool returns a valid project tool definition named name.
func projectTool(name string) agenticrc.Tool {
	return agenticrc.Tool{
		Name: name,
		Install: agenticrc.ToolInstall{
			URL:            "https://example.test/install.sh",
			Checksum:       strings.Repeat("a", 64),
			VersionCommand: name + " --version",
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
