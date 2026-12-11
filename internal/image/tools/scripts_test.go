package tools

import (
	"io/fs"
	"maps"
	"os/exec"
	"slices"
	"strings"
	"testing"

	df "github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_renderScript(t *testing.T) {
	scripts := map[string]any{
		"aqua-run.sh":             nil,
		"aqua-update.sh":          defaultAquaUpdateVars(),
		"claude-marketplaces.sh":  defaultMarketplacesVars(),
		"copilot-marketplaces.sh": defaultMarketplacesVars(),
		"dockerd-entrypoint.sh":   defaultDockerdEntrypointVars(),
		"dockerd-init.sh":         nil,
		"javatrust.sh":            defaultJavaTrustVars(),
		"mavensettings.sh":        defaultMavenSettingsVars(),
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

	t.Run("fills in the vars without a trailing empty line", func(t *testing.T) {
		// Arrange
		vars := defaultMavenSettingsVars()
		vars.PortEnv = "TEST_PORT"
		vars.SettingsTemplate = "/test/template.xml"

		// Act
		lines := renderScript("mavensettings.sh", vars)

		// Assert
		assert.Contains(t, lines, `maven_port="${TEST_PORT:-}"`)
		assert.Contains(t, lines, "maven_template=/test/template.xml")
		assert.Equal(t, "fi", lines[len(lines)-1])
	})

	t.Run("panics on vars missing a field the script uses", func(t *testing.T) {
		// Act + Assert
		assert.Panics(t, func() { renderScript("mavensettings.sh", defaultMarketplacesVars()) })
	})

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
	for _, img := range []ImageInfo{{}, {Extras: []string{"java"}}} {
		suffix := " " + strings.Join(img.Extras, ",")
		scripts["claude"+suffix] = toolEntrypoint(toolClaude, "claude-marketplaces.sh", img)
		scripts["copilot"+suffix] = toolEntrypoint(toolCopilot, "copilot-marketplaces.sh", img)
		scripts["opencode"+suffix] = toolEntrypoint(toolOpencode, noMarketplaces, img)
		scripts["pi"+suffix] = toolEntrypoint(toolPi, noMarketplaces, img)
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
