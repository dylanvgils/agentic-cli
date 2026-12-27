package aqua

import (
	"path/filepath"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/image/sidecars"
	"github.com/dylanvgils/agentic-cli/internal/image/toolimage"
	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams/iostreamstest"
	"github.com/dylanvgils/agentic-cli/internal/infra/redact"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker/dockertest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestService_Resolve(t *testing.T) {
	t.Run("runs aqua and returns each file's bumps with aqua's warnings", func(t *testing.T) {
		// Arrange
		project := agenticrc.Project{Layers: []agenticrc.Layer{
			rcLayer("/example.test/.agenticrc.toml", "example/one@v1.0.0"),
		}}
		var configs []string
		d := &dockertest.Fake{
			AquaUpdateFn: aquaReturns(&configs, []string{"example/one@v1.2.0"}, "WARN could not look up\n"),
		}

		// Act
		plan, err := New(d, fakeToken("test-secret")).Resolve(project, nil, "registry.example.test")

		// Assert
		require.NoError(t, err)
		assert.Equal(t, Plan{
			Files: []FileBumps{{
				Path:  "/example.test/.agenticrc.toml",
				Bumps: []Bump{{Package: "example/one", Current: "v1.0.0", Latest: "v1.2.0"}},
			}},
			Warnings: []string{"WARN could not look up"},
		}, plan)
		assert.Equal(t, []string{toolimage.AquaConfig([]string{"example/one@v1.0.0"})}, configs)
		assert.Equal(t, []redact.String{"test-secret"}, d.AquaTokens)
	})

	t.Run("unexpected update output is an error", func(t *testing.T) {
		// Arrange
		project := agenticrc.Project{Layers: []agenticrc.Layer{
			rcLayer("/example.test/.agenticrc.toml", "example/one@v1.0.0"),
		}}
		d := &dockertest.Fake{AquaUpdateFn: func(string) (string, error) { return "garbage", nil }}

		// Act
		_, err := New(d, fakeToken("")).Resolve(project, nil, "")

		// Assert
		require.EqualError(t, err, "aqua update: unexpected output: garbage")
	})

	t.Run("no aqua packages skips aqua", func(t *testing.T) {
		// Arrange
		built := false
		d := &dockertest.Fake{BuildAquaImageFn: func(sidecars.BuildOptions) error {
			built = true
			return nil
		}}

		// Act
		plan, err := New(d, fakeToken("")).Resolve(agenticrc.Project{}, nil, "")

		// Assert
		require.NoError(t, err)
		assert.Equal(t, Plan{}, plan)
		assert.False(t, built)
	})
}

func TestService_Apply(t *testing.T) {
	const original = "[build]\naqua_packages = [\"example/one@v1.0.0\", \"example/two@2.0.0\"]\n"

	t.Run("writes the changed entries", func(t *testing.T) {
		// Arrange
		path := writeRC(t, t.TempDir(), original)
		plan := Plan{Files: []FileBumps{{Path: path, Bumps: []Bump{
			{Package: "example/one", Current: "v1.0.0", Latest: "v1.2.0"},
			{Package: "example/two", Current: "2.0.0", Latest: "2.0.0"},
		}}}}

		// Act
		updated, err := New(&dockertest.Fake{}, fakeToken("")).Apply(plan)

		// Assert
		assert.Equal(t, 1, updated)
		require.NoError(t, err)
		assert.Equal(t, "[build]\naqua_packages = [\"example/one@v1.2.0\", \"example/two@2.0.0\"]\n", readFile(t, path))
	})

	t.Run("an update that fails validation leaves the file untouched", func(t *testing.T) {
		// Arrange
		path := writeRC(t, t.TempDir(), original)
		plan := Plan{Files: []FileBumps{{Path: path, Bumps: []Bump{
			{Package: "example/one", Current: "v1.0.0", Latest: "v1 2"},
		}}}}

		// Act
		updated, err := New(&dockertest.Fake{}, fakeToken("")).Apply(plan)

		// Assert
		assert.Zero(t, updated)
		require.EqualError(t, err, "not writing the update: "+path+`: invalid [build] aqua_packages entry "example/one@v1 2": must be <owner>/<name>@<version>`)
		assert.Equal(t, original, readFile(t, path))
	})

	t.Run("a failed file doesn't stop the others", func(t *testing.T) {
		// Arrange
		iostreamstest.StubErr(t)
		const content = "[build]\naqua_packages = [\"example/one@v1.0.0\"]\n"
		const want = "[build]\naqua_packages = [\"example/one@v1.2.0\"]\n"
		bumps := []Bump{{Package: "example/one", Current: "v1.0.0", Latest: "v1.2.0"}}
		first := writeRC(t, t.TempDir(), content)
		missing := filepath.Join(t.TempDir(), ".agenticrc.toml")
		last := writeRC(t, t.TempDir(), content)
		plan := Plan{Files: []FileBumps{
			{Path: first, Bumps: bumps},
			{Path: missing, Bumps: bumps},
			{Path: last, Bumps: bumps},
		}}

		// Act
		updated, err := New(&dockertest.Fake{}, fakeToken("")).Apply(plan)

		// Assert
		assert.Equal(t, 2, updated)
		require.EqualError(t, err, "update failed for "+missing)
		assert.Equal(t, want, readFile(t, first))
		assert.Equal(t, want, readFile(t, last))
	})

	t.Run("a file without changes isn't read or written", func(t *testing.T) {
		// Arrange
		missing := filepath.Join(t.TempDir(), ".agenticrc.toml")
		plan := Plan{Files: []FileBumps{{Path: missing, Bumps: []Bump{
			{Package: "example/one", Current: "v1.0.0", Latest: "v1.0.0"},
		}}}}

		// Act
		updated, err := New(&dockertest.Fake{}, fakeToken("")).Apply(plan)

		// Assert
		assert.Zero(t, updated)
		require.NoError(t, err)
		assert.NoFileExists(t, missing)
	})
}

func TestPlan_Changed(t *testing.T) {
	for _, tc := range []struct {
		name string
		plan Plan
		want bool
	}{
		{name: "empty plan is unchanged"},
		{
			name: "every package at latest is unchanged",
			plan: Plan{Files: []FileBumps{{Bumps: []Bump{{Current: "v1", Latest: "v1"}}}}},
		},
		{
			name: "one newer package is a change",
			plan: Plan{
				Files: []FileBumps{{Bumps: []Bump{{Current: "v1", Latest: "v1"}}}, {Bumps: []Bump{{Current: "v1", Latest: "v2"}}}},
			},
			want: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			result := tc.plan.Changed()

			// Assert
			assert.Equal(t, tc.want, result)
		})
	}
}

func Test_collect(t *testing.T) {
	layers := []agenticrc.Layer{
		rcLayer("/outer/.agenticrc.toml", "example/one@v1.0.0"),
		rcLayer("/middle/.agenticrc.toml"),
		rcLayer("/inner/.agenticrc.toml", "example/two@2.0.0"),
	}

	for _, tc := range []struct {
		name    string
		filter  []string
		want    []FileBumps
		wantErr string
	}{
		{
			name: "returns each layer with aqua packages, in layer order",
			want: []FileBumps{
				{Path: "/outer/.agenticrc.toml", Bumps: []Bump{{Package: "example/one", Current: "v1.0.0", Latest: "v1.0.0"}}},
				{Path: "/inner/.agenticrc.toml", Bumps: []Bump{{Package: "example/two", Current: "2.0.0", Latest: "2.0.0"}}},
			},
		},
		{
			name:    "a filter name in no layer is an error",
			filter:  []string{"example/other"},
			wantErr: "aqua package example/other is in no .agenticrc.toml that applies here",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			files, err := collect(layers, tc.filter)

			// Assert
			if tc.wantErr != "" {
				require.EqualError(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, files)
		})
	}
}

func Test_layerBumps(t *testing.T) {
	// Arrange
	layer := rcLayer("/example.test/.agenticrc.toml", "example/one@v1.0.0", "example/two@2.0.0")

	// Act
	bumps := layerBumps(layer, []string{"example/two"})

	// Assert
	assert.Equal(t, []Bump{{Package: "example/two", Current: "2.0.0", Latest: "2.0.0"}}, bumps)
}

func Test_uniquePackages(t *testing.T) {
	// Arrange
	files := []FileBumps{
		{Bumps: []Bump{{Package: "example/one", Current: "v1.0.0"}, {Package: "example/two", Current: "2.0.0"}}},
		{Bumps: []Bump{{Package: "example/one", Current: "v1.1.0"}}},
	}

	// Act
	packages := uniquePackages(files)

	// Assert
	assert.Equal(t, []string{"example/one@v1.0.0", "example/two@2.0.0"}, packages)
}

func Test_parseWarnings(t *testing.T) {
	// Act
	warnings := parseWarnings("WARN one\n\n  WARN two  \n")

	// Assert
	assert.Equal(t, []string{"WARN one", "WARN two"}, warnings)
}

func Test_rewrite(t *testing.T) {
	bump := Bump{Package: "example/one", Current: "1.2", Latest: "1.4"}

	for _, tc := range []struct {
		name    string
		text    string
		bumps   []Bump
		want    string
		wantErr string
	}{
		{
			name: "replaces each changed entry once and skips unchanged ones",
			text: `["example/one@1.2", "example/two@2.0", "example/one@1.2"]`,
			bumps: []Bump{
				bump,
				{Package: "example/two", Current: "2.0", Latest: "2.0"},
				bump,
			},
			want: `["example/one@1.4", "example/two@2.0", "example/one@1.4"]`,
		},
		{
			name:    "a changed entry missing from the text is an error",
			text:    `["example/one@1.3"]`,
			bumps:   []Bump{bump},
			wantErr: "aqua package example/one@1.2 not found; did the file change?",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			result, err := rewrite(tc.text, tc.bumps)

			// Assert
			if tc.wantErr != "" {
				require.EqualError(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, result)
		})
	}
}

func Test_replaceQuoted(t *testing.T) {
	for _, tc := range []struct {
		name      string
		text      string
		want      string
		wantFound bool
	}{
		{name: "double quotes", text: `["example/one@1.2"]`, want: `["example/one@1.4"]`, wantFound: true},
		{name: "single quotes", text: `['example/one@1.2']`, want: `['example/one@1.4']`, wantFound: true},
		{name: "a longer version isn't a match", text: `["example/one@1.2.3"]`, want: `["example/one@1.2.3"]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			result, found := replaceQuoted(tc.text, "example/one@1.2", "example/one@1.4")

			// Assert
			assert.Equal(t, tc.want, result)
			assert.Equal(t, tc.wantFound, found)
		})
	}
}
