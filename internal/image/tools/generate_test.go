package tools

import (
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildOptions_Overrides(t *testing.T) {
	for _, tc := range []struct {
		name string
		opts BuildOptions
		want []string
	}{
		{name: "nothing without overrides"},
		{
			name: "base and apt lists",
			opts: BuildOptions{BaseOverride: []string{"java", "dotnet"}, AptPackages: []string{"curl", "jq"}},
			want: []string{"base: java, dotnet", "apt: curl, jq"},
		},
		{
			name: "empty exact base and apt",
			opts: BuildOptions{BaseExact: true, AptExact: true},
			want: []string{"base: (none, exact)", "apt: (none, exact)"},
		},
		{
			name: "aqua list",
			opts: BuildOptions{AquaPackages: []string{"example/tool@v1.0.0"}},
			want: []string{"aqua: example/tool@v1.0.0"},
		},
		{
			name: "a list wins over exact",
			opts: BuildOptions{BaseOverride: []string{"java"}, BaseExact: true},
			want: []string{"base: java"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			result := tc.opts.Overrides()

			// Assert
			assert.Equal(t, tc.want, result)
		})
	}
}

func TestBuildOptions_ForTool(t *testing.T) {
	for _, tc := range []struct {
		name string
		tool string
		base []string
		want []string
	}{
		{name: "tool without extras keeps the base", tool: "claude", base: []string{"java"}, want: []string{"java"}},
		{name: "required extra is added", tool: "pi", want: []string{"node"}},
		{name: "required extra is sorted in", tool: "pi", base: []string{"java", "go"}, want: []string{"go", "java", "node"}},
		{name: "selected required extra is kept once", tool: "pi", base: []string{"node"}, want: []string{"node"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			opts := BuildOptions{BaseOverride: tc.base}

			// Act
			result := opts.ForTool(tc.tool)

			// Assert
			assert.Equal(t, tc.want, result.BaseOverride)
		})
	}
}

func TestGenerateDockerfile(t *testing.T) {
	// Act
	content, err := GenerateDockerfile("claude", BuildOptions{})

	// Assert
	require.NoError(t, err)
	assert.Contains(t, content, "FROM")
	assert.Contains(t, content, "claude")
}

func TestGenerateDockerfile_addsToolExtras(t *testing.T) {
	// Act
	content, err := GenerateDockerfile("pi", BuildOptions{})

	// Assert
	require.NoError(t, err)
	assert.Contains(t, content, "AS node")
	assert.Contains(t, content, "FROM node AS tool")
}

func Test_composeStages(t *testing.T) {
	t.Run("no custom installs matches pre-existing stage order", func(t *testing.T) {
		// Act
		stages, err := composeStages("claude", []string{"java"}, BuildOptions{})

		// Assert
		require.NoError(t, err)
		require.Len(t, stages, 3)
		assert.Equal(t, "base", stages[0].From.As)
		assert.Equal(t, "java", stages[1].From.As)
		assert.Equal(t, "tool", stages[2].From.As)
		assert.Equal(t, "java", stages[2].From.Image)
	})

	t.Run("custom installs stage inserted after extras before tool", func(t *testing.T) {
		// Arrange
		opts := BuildOptions{CustomInstalls: []agenticrc.CustomInstall{{Name: "helm", Run: []string{"true"}}}}

		// Act
		stages, err := composeStages("claude", []string{"java"}, opts)

		// Assert
		require.NoError(t, err)
		require.Len(t, stages, 4)
		assert.Equal(t, "base", stages[0].From.As)
		assert.Equal(t, "java", stages[1].From.As)
		assert.Equal(t, "custom-installs", stages[2].From.As)
		assert.Equal(t, "java", stages[2].From.Image)
		assert.Equal(t, "tool", stages[3].From.As)
		assert.Equal(t, "custom-installs", stages[3].From.Image)
	})

	t.Run("aqua builds from base and its copy stage goes after extras before custom installs", func(t *testing.T) {
		// Arrange
		opts := BuildOptions{
			AquaPackages:   []string{"example/tool@v1.0.0"},
			CustomInstalls: []agenticrc.CustomInstall{{Name: "helm", Run: []string{"true"}}},
		}

		// Act
		stages, err := composeStages("claude", []string{"java"}, opts)

		// Assert
		require.NoError(t, err)
		require.Len(t, stages, 6)
		assert.Equal(t, dockerfile.From{Image: "base", As: "aqua"}, stages[2].From)
		assert.Equal(t, dockerfile.From{Image: "java", As: "aqua-packages"}, stages[3].From)
		assert.Equal(t, dockerfile.From{Image: "aqua-packages", As: "custom-installs"}, stages[4].From)
		assert.Equal(t, "custom-installs", stages[5].From.Image)
	})

	t.Run("custom installs stage inserted directly after base when no extras", func(t *testing.T) {
		// Arrange
		opts := BuildOptions{CustomInstalls: []agenticrc.CustomInstall{{Name: "helm", Run: []string{"true"}}}}

		// Act
		stages, err := composeStages("claude", nil, opts)

		// Assert
		require.NoError(t, err)
		require.Len(t, stages, 3)
		assert.Equal(t, "custom-installs", stages[1].From.As)
		assert.Equal(t, "base", stages[1].From.Image)
	})
}

func TestBuildExtraStages(t *testing.T) {
	t.Run("empty", func(t *testing.T) {
		// Act
		stages, prev, err := buildExtraStages([]string{}, nil)

		// Assert
		require.NoError(t, err)
		assert.Empty(t, stages)
		assert.Equal(t, "base", prev)
	})

	t.Run("multiple", func(t *testing.T) {
		// Act
		stages, prev, err := buildExtraStages([]string{"java", "dotnet"}, nil)

		// Assert
		require.NoError(t, err)
		assert.Len(t, stages, 2)
		assert.Equal(t, "java", stages[0].From.As)
		assert.Equal(t, "dotnet", stages[1].From.As)
		assert.Equal(t, "java", stages[1].From.Image)
		assert.Equal(t, "dotnet", prev)
	})

	t.Run("unknown extra returns error", func(t *testing.T) {
		// Act
		stages, _, err := buildExtraStages([]string{"unknown"}, nil)

		// Assert
		require.Error(t, err)
		assert.Nil(t, stages)
	})
}

func TestResolveToolStage(t *testing.T) {
	t.Run("known tool builds from prev with cache-bust and skip-checksum args first", func(t *testing.T) {
		// Act
		stage, err := resolveToolStage("claude", "base", ImageInfo{})

		// Assert
		require.NoError(t, err)
		assert.Equal(t, dockerfile.From{Image: "base", As: "tool"}, stage.From)
		require.GreaterOrEqual(t, len(stage.Instructions), 3)
		assert.Equal(t, []dockerfile.Instruction{
			dockerfile.Arg{Key: "CACHEBUST", Default: ""},
			dockerfile.Run{Command: `: "${CACHEBUST}"`},
			dockerfile.Arg{Key: "SKIP_INSTALL_CHECKSUM", Default: "false"},
		}, stage.Instructions[:3])
	})

	t.Run("unknown tool returns error", func(t *testing.T) {
		// Act
		_, err := resolveToolStage("unknown", "base", ImageInfo{})

		// Assert
		assert.ErrorContains(t, err, "unknown")
	})
}

func TestSortByKnownExtras(t *testing.T) {
	t.Run("sorts into known extras order", func(t *testing.T) {
		// Arrange
		input := []string{"java", "go", "dotnet"}

		// Act
		result := sortByKnownExtras(input)

		// Assert
		assert.Equal(t, []string{"dotnet", "go", "java"}, result)
	})

	t.Run("deduplicates", func(t *testing.T) {
		// Act
		result := sortByKnownExtras([]string{"java", "dotnet", "java"})

		// Assert
		assert.Equal(t, []string{"dotnet", "java"}, result)
	})

	t.Run("does not mutate input", func(t *testing.T) {
		// Arrange
		input := []string{"java", "dotnet"}

		// Act
		_ = sortByKnownExtras(input)

		// Assert
		assert.Equal(t, []string{"java", "dotnet"}, input)
	})
}
