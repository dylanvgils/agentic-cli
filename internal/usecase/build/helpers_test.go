package build

import (
	"github.com/dylanvgils/agentic-cli/internal/image/tool"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker/dockertest"
)

// stubBuilds makes d's BuildTool record each built tool and return err.
func stubBuilds(d *dockertest.Fake, err error) *[]string {
	built := &[]string{}
	d.BuildToolFn = func(t tool.Tool, _ string, _ tools.BuildOptions) error {
		*built = append(*built, t.Name)
		return err
	}
	return built
}

// newPlan returns a Plan building names in the agentic namespace with opts.
func newPlan(opts tools.BuildOptions, names ...string) Plan {
	targets := make([]Target, len(names))
	for i, name := range names {
		targets[i] = Target{
			Tool:  tool.Tool{Name: name},
			Image: "agentic-" + name,
		}
	}
	return Plan{Targets: targets, Opts: opts}
}

// testRegistry returns a registry of tools with only names.
func testRegistry() *tool.Registry {
	return tool.NewRegistry(
		tool.Tool{Name: "claude"},
		tool.Tool{Name: "copilot"},
		tool.Tool{Name: "opencode"},
	)
}
