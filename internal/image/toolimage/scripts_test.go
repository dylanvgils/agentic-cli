package toolimage

import (
	"os/exec"
	"strings"
	"testing"

	df "github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
	"github.com/dylanvgils/agentic-cli/internal/image/layers"
	"github.com/dylanvgils/agentic-cli/internal/image/tools/builtin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEntrypointScripts_shellcheck(t *testing.T) {
	if _, err := exec.LookPath("shellcheck"); err != nil {
		t.Skip("shellcheck not available")
	}
	scripts := map[string]df.Heredoc{
		"dockerd entrypoint": dockerdEntrypointScript(),
		"dockerd init":       dockerdInitScript(),
	}
	set := layers.Builtin()
	allExtras, err := lookupExtras(set, set.Extras())
	require.NoError(t, err)
	for _, spec := range builtin.Tools() {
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
