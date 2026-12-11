//go:build integration

package microsandbox

import (
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/image/layers"
	"github.com/dylanvgils/agentic-cli/internal/image/tools/builtin"
	"github.com/dylanvgils/agentic-cli/test/integration/platform"
	"github.com/stretchr/testify/assert"
)

// TestMicrosandboxToolSmoke checks every tool's image starts the tool through its entrypoint in a microsandbox VM, with
// the default memory limit, since copilot is OOM-killed under the work dir's.
func TestMicrosandboxToolSmoke(t *testing.T) {
	for _, builtinTool := range builtin.Tools() {
		name := builtinTool.Name
		t.Run(name+" prints its version", func(t *testing.T) {
			// Each loads its own image into msb
			t.Parallel()

			// Act
			out := platform.NewToolRun(t).
				ForTool(name).
				InMicrosandbox().
				WithDefaultMemory().
				RunTool("--version")

			// Assert
			assert.Regexp(t, `\d+\.\d+\.\d+`, out)
		})
	}
}

// TestMicrosandboxLayerSmoke checks every extra base layer's runtime starts in a microsandbox VM, through the version
// script the layer installs; parallel, as MicrosandboxMain already loaded the image.
func TestMicrosandboxLayerSmoke(t *testing.T) {
	set := layers.Builtin()
	for _, name := range set.Extras() {
		t.Run(name+" prints its version", func(t *testing.T) {
			t.Parallel()

			// Act
			out := platform.NewToolRun(t).
				InNamespace(platform.LayersNamespace).
				InMicrosandbox().
				WithDefaultMemory().
				Run("agentic-version-" + name)

			// Assert
			assert.Regexp(t, `\d+\.\d+\.\d+`, out)
		})
	}
}
