package toolimage

import (
	"io/fs"
	"maps"
	"os/exec"
	"slices"
	"strings"
	"testing"

	df "github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
	"github.com/dylanvgils/agentic-cli/internal/image/layers"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/image/tools/claude"
	"github.com/dylanvgils/agentic-cli/internal/image/tools/copilot"
	"github.com/dylanvgils/agentic-cli/internal/image/tools/opencode"
	"github.com/dylanvgils/agentic-cli/internal/image/tools/pi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_renderScript(t *testing.T) {
	scripts := map[string]any{
		"aqua-run.sh":           nil,
		"aqua-update.sh":        defaultAquaUpdateVars(),
		"dockerd-entrypoint.sh": defaultDockerdEntrypointVars(),
		"dockerd-init.sh":       nil,
	}

	t.Run("covers every embedded script", func(t *testing.T) {
		// Act
		paths, err := fs.Glob(scriptFS, "scripts/*.sh")

		// Assert
		require.NoError(t, err)
		names := make([]string, 0, len(paths))
		for _, path := range paths {
			names = append(names, strings.TrimPrefix(path, "scripts/"))
		}
		assert.ElementsMatch(t, slices.Collect(maps.Keys(scripts)), names)
	})

	for name, vars := range scripts {
		t.Run("renders "+name, func(t *testing.T) {
			// Act
			lines := renderScript(name, vars)

			// Assert
			assert.NotEmpty(t, lines)
			assert.NotContains(t, strings.Join(lines, "\n"), "{{")
		})
	}

	t.Run("panics on an unknown script", func(t *testing.T) {
		// Act + Assert
		assert.Panics(t, func() { renderScript("test-missing.sh", nil) })
	})
}

func TestToolEntrypoints_shellcheck(t *testing.T) {
	if _, err := exec.LookPath("shellcheck"); err != nil {
		t.Skip("shellcheck not available")
	}
	scripts := map[string]df.Heredoc{
		"dockerd entrypoint": dockerdEntrypointScript(),
		"dockerd init":       dockerdInitScript(),
	}
	specs := []tools.Tool{
		claude.New("test-checksum"),
		copilot.New("test-checksum"),
		opencode.New("test-checksum"),
		pi.New("test-checksum"),
	}
	set := layers.Builtin()
	allExtras, err := lookupExtras(set, set.Extras())
	require.NoError(t, err)
	for _, spec := range specs {
		scripts[spec.Name] = toolEntrypoint(spec.Name, spec.Build.MarketplacesScript, nil)
		scripts[spec.Name+" all extras"] = toolEntrypoint(spec.Name, spec.Build.MarketplacesScript, allExtras)
	}

	for name, script := range scripts {
		t.Run(name+" passes shellcheck", func(t *testing.T) {
			// Arrange
			cmd := exec.Command("shellcheck", "-")
			cmd.Stdin = strings.NewReader(heredocBody(script))

			// Act
			out, err := cmd.CombinedOutput()

			// Assert
			assert.NoError(t, err, string(out))
		})
	}
}
