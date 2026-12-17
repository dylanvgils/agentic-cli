package toolimage

import (
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
	"github.com/dylanvgils/agentic-cli/internal/image/layers"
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
	set := layers.Builtin()

	for _, tc := range []struct {
		name   string
		extras []string
		base   []string
		want   []string
	}{
		{name: "tool without extras keeps the base", base: []string{"java"}, want: []string{"java"}},
		{
			name:   "required extra is sorted in",
			extras: []string{"node"},
			base:   []string{"java", "go"},
			want:   []string{"go", "java", "node"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			opts := BuildOptions{BaseOverride: tc.base}
			example := testTool()
			example.Build.Extras = tc.extras

			// Act
			result := opts.ForTool(example, set)

			// Assert
			assert.Equal(t, tc.want, result.BaseOverride)
		})
	}
}

func TestBuildOptions_ForTool_idempotent(t *testing.T) {
	// Arrange
	set := layers.Builtin()
	example := testTool()
	example.Build.Extras = []string{"node", "go"}
	opts := BuildOptions{BaseOverride: []string{"node", "java"}}
	once := opts.ForTool(example, set)

	// Act
	twice := once.ForTool(example, set)

	// Assert
	assert.Equal(t, once, twice)
}

func TestGenerateDockerfile(t *testing.T) {
	// Arrange
	set := layers.Builtin()

	// Act
	content, err := GenerateDockerfile(testTool(), set, BuildOptions{})

	// Assert
	require.NoError(t, err)
	assert.Contains(t, content, "FROM")
	assert.Contains(t, content, "example")
}

func TestGenerateDockerfile_customSet(t *testing.T) {
	// Arrange
	base := layers.Layer{
		Name:    layers.BaseName,
		Version: "test-version",
	}
	fake := layers.Layer{
		Name:    "fake",
		Version: "1.0.0",
		Stage: func(prevStage, version string) dockerfile.Stage {
			return dockerfile.NewStage(dockerfile.From{Image: prevStage, As: "fake"}).
				Add(dockerfile.Run{Command: "install-fake " + version}).
				Build()
		},
	}
	set := layers.NewSet(base, fake)
	opts := BuildOptions{BaseOverride: []string{"fake"}}

	// Act
	content, err := GenerateDockerfile(testTool(), set, opts)

	// Assert
	require.NoError(t, err)
	assert.Contains(t, content, "FROM base AS fake")
	assert.Contains(t, content, "RUN install-fake 1.0.0")
	assert.Contains(t, content, "FROM fake AS tool")
}

func TestGenerateDockerfile_addsToolExtras(t *testing.T) {
	// Arrange
	set := layers.Builtin()
	example := testTool()
	example.Build.Extras = []string{"node"}

	// Act
	content, err := GenerateDockerfile(example, set, BuildOptions{})

	// Assert
	require.NoError(t, err)
	assert.Contains(t, content, "AS node")
	assert.Contains(t, content, "FROM node AS tool")
}

func Test_composeStages(t *testing.T) {
	set := layers.Builtin()

	t.Run("no custom installs matches pre-existing stage order", func(t *testing.T) {
		// Act
		stages, err := composeStages(testTool(), set, []string{"java"}, BuildOptions{})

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
		stages, err := composeStages(testTool(), set, []string{"java"}, opts)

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
		stages, err := composeStages(testTool(), set, []string{"java"}, opts)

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
		stages, err := composeStages(testTool(), set, nil, opts)

		// Assert
		require.NoError(t, err)
		require.Len(t, stages, 3)
		assert.Equal(t, "custom-installs", stages[1].From.As)
		assert.Equal(t, "base", stages[1].From.Image)
	})
}

func Test_lookupExtras(t *testing.T) {
	set := layers.Builtin()

	t.Run("returns the named extras in order", func(t *testing.T) {
		// Act
		found, err := lookupExtras(set, []string{"java", "dotnet"})

		// Assert
		require.NoError(t, err)
		assert.Equal(t, "java", found[0].Name)
		assert.Equal(t, "dotnet", found[1].Name)
	})

	for _, name := range []string{"ruby", layers.BaseName} {
		t.Run(name+" is not an extra", func(t *testing.T) {
			// Act
			_, err := lookupExtras(set, []string{name})

			// Assert
			require.EqualError(t, err, `unknown base "`+name+`" (valid: docker, dotnet, go, java, node)`)
		})
	}
}

func TestCheckBases(t *testing.T) {
	set := layers.Builtin()
	rc := &agenticrc.Config{Tools: []agenticrc.Tool{
		{Name: "good", Build: agenticrc.ToolBuild{Bases: []string{"node"}}},
		{Name: "bad", Build: agenticrc.ToolBuild{Bases: []string{"ruby"}}},
	}}

	for _, tc := range []struct {
		name    string
		tools   []string
		wantErr string
	}{
		{
			name:  "ignores tools that aren't built and tools rc doesn't define",
			tools: []string{"good", "claude"},
		},
		{
			name:    "refuses an unknown base",
			tools:   []string{"good", "bad"},
			wantErr: `tool "bad": build.bases: unknown base "ruby" (valid: docker, dotnet, go, java, node)`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			err := CheckBases(set, rc, tc.tools...)

			// Assert
			if tc.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.EqualError(t, err, tc.wantErr)
		})
	}
}

func Test_buildExtraStages(t *testing.T) {
	stage := func(prevStage, version string) dockerfile.Stage {
		return dockerfile.NewStage(dockerfile.From{Image: prevStage + "@" + version}).Build()
	}
	extras := []layers.Layer{
		{Name: "test-a", Version: "test-default-a", Stage: stage},
		{Name: "test-b", Version: "test-default-b", Stage: stage},
	}

	t.Run("empty", func(t *testing.T) {
		// Act
		stages, prev := buildExtraStages(nil, nil)

		// Assert
		assert.Empty(t, stages)
		assert.Equal(t, "base", prev)
	})

	t.Run("chains each FROM the previous at its override or default version", func(t *testing.T) {
		// Act
		stages, prev := buildExtraStages(extras, map[string]string{"test-b": "test-override"})

		// Assert
		require.Len(t, stages, 2)
		assert.Equal(t, "base@test-default-a", stages[0].From.Image)
		assert.Equal(t, "test-a@test-override", stages[1].From.Image)
		assert.Equal(t, "test-b", prev)
	})
}

func Test_resolveToolStage(t *testing.T) {
	// Act
	stage := resolveToolStage(testTool(), "base", nil)

	// Assert - cache busting and the skip-checksum arg come first
	assert.Equal(t, dockerfile.From{Image: "base", As: "tool"}, stage.From)
	require.GreaterOrEqual(t, len(stage.Instructions), 3)
	assert.Equal(t, []dockerfile.Instruction{
		dockerfile.Arg{Key: "CACHEBUST", Default: ""},
		dockerfile.Run{Command: `: "${CACHEBUST}"`},
		dockerfile.Arg{Key: "SKIP_INSTALL_CHECKSUM", Default: "false"},
	}, stage.Instructions[:3])
}

func Test_cacheBustInstructions(t *testing.T) {
	// Act
	result := cacheBustInstructions()

	// Assert
	assert.Equal(t, []dockerfile.Instruction{
		dockerfile.Arg{Key: "CACHEBUST", Default: ""},
		dockerfile.Run{Command: `: "${CACHEBUST}"`},
	}, result)
}
