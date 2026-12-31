package toolimage

import (
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/image/layers"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/stretchr/testify/assert"
)

func TestInputsHash(t *testing.T) {
	set := layers.Builtin()
	recorded := InputsHash(testTool(), set, BuildOptions{})
	helm := agenticrc.CustomInstall{
		Name: "helm",
		Run:  []string{"echo helm"},
	}
	otherInstall := testTool()
	otherInstall.Build.Install.Checksum = "other-checksum"

	for _, tc := range []struct {
		name string
		tool tools.Tool
		opts BuildOptions
		same bool
	}{
		{
			name: "is the same for the same inputs",
			tool: testTool(),
			same: true,
		},
		{
			name: "ignores cache keys and custom installs",
			tool: testTool(),
			opts: BuildOptions{
				CacheBust:      "test-cachebust",
				CustomInstalls: []agenticrc.CustomInstall{helm},
			},
			same: true,
		},
		{
			name: "changes with the registry",
			tool: testTool(),
			opts: BuildOptions{Registry: "registry.example.test"},
		},
		{
			name: "changes with the tool's Dockerfile",
			tool: otherInstall,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			got := InputsHash(tc.tool, set, tc.opts)

			// Assert
			assert.Equal(t, tc.same, got == recorded)
		})
	}

	t.Run("is empty for an unknown base", func(t *testing.T) {
		// Act
		got := InputsHash(testTool(), set, BuildOptions{BaseOverride: []string{"unknown"}})

		// Assert
		assert.Empty(t, got)
	})
}
