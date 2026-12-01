package aquaupdate

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestService_Resolve(t *testing.T) {
	outer := t.TempDir()
	middle := filepath.Join(outer, "middle")
	inner := filepath.Join(middle, "inner")
	require.NoError(t, os.MkdirAll(inner, 0o700))
	writeRC(t, outer, "root = true\n[build]\naqua_packages = [\"example/outer@v1.0.0\"]\n")
	middlePath := writeRC(t, middle, "root = true\n[build]\naqua_packages = [\"example/one@v1.0.0\", \"example/two@2.0.0\"]\n")
	innerPath := writeRC(t, inner, "[build]\naqua_packages = [\"example/one@v1.1.0\", \"example/three@v3.0.0\"]\n")
	project, err := agenticrc.Load(inner)
	require.NoError(t, err)
	latest := []string{"example/one@v1.2.0", "example/two@v2.1.0", "example/three@v3.0.0"}

	t.Run("collects each file's own packages up to root = true and asks aqua once on the registry's base", func(t *testing.T) {
		// Arrange
		var configs []string
		var opts tools.BuildOptions
		d := &fakeDocker{
			buildAquaImage: func(_ string, o tools.BuildOptions) error {
				opts = o
				return nil
			},
			aquaUpdate: aquaReturns(&configs, latest, "WARN could not look up\n\n"),
		}

		// Act
		plan, err := New(d).Resolve(project, nil, "registry.example.test")

		// Assert
		require.NoError(t, err)
		assert.Equal(t, Plan{
			Files: []FileBumps{
				{Path: middlePath, Bumps: []Bump{
					{Package: "example/one", Current: "v1.0.0", Latest: "v1.2.0"},
					{Package: "example/two", Current: "2.0.0", Latest: "2.1.0"},
				}},
				{Path: innerPath, Bumps: []Bump{
					{Package: "example/one", Current: "v1.1.0", Latest: "v1.2.0"},
					{Package: "example/three", Current: "v3.0.0", Latest: "v3.0.0"},
				}},
			},
			Warnings: []string{"WARN could not look up"},
		}, plan)
		assert.Equal(t, []string{tools.AquaConfig([]string{"example/one@v1.0.0", "example/two@2.0.0", "example/three@v3.0.0"})}, configs)
		assert.Equal(t, tools.BuildOptions{Registry: "registry.example.test"}, opts)
	})

	t.Run("filter limits the run to the named packages", func(t *testing.T) {
		// Arrange
		var configs []string
		d := &fakeDocker{aquaUpdate: aquaReturns(&configs, []string{"example/two@v2.1.0"}, "")}

		// Act
		plan, err := New(d).Resolve(project, []string{"example/two"}, "")

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []FileBumps{{Path: middlePath, Bumps: []Bump{{Package: "example/two", Current: "2.0.0", Latest: "2.1.0"}}}}, plan.Files)
		assert.Equal(t, []string{tools.AquaConfig([]string{"example/two@2.0.0"})}, configs)
	})

	t.Run("filter naming a package in no file fails before running aqua", func(t *testing.T) {
		// Arrange
		var configs []string
		d := &fakeDocker{aquaUpdate: aquaReturns(&configs, nil, "")}

		// Act
		_, err := New(d).Resolve(project, []string{"example/outer"}, "")

		// Assert
		require.EqualError(t, err, "aqua package example/outer is in no .agenticrc.toml that applies here")
		assert.Empty(t, configs)
	})

	t.Run("no aqua packages skips aqua", func(t *testing.T) {
		// Arrange
		built := false
		d := &fakeDocker{buildAquaImage: func(string, tools.BuildOptions) error {
			built = true
			return nil
		}}

		// Act
		plan, err := New(d).Resolve(agenticrc.Project{}, nil, "")

		// Assert
		require.NoError(t, err)
		assert.Equal(t, Plan{}, plan)
		assert.False(t, built)
	})

	t.Run("aqua failure is returned", func(t *testing.T) {
		// Arrange
		d := &fakeDocker{aquaUpdate: func(string, string) (string, string, error) {
			return "", "", errors.New("github unreachable")
		}}

		// Act
		_, err := New(d).Resolve(project, nil, "")

		// Assert
		require.EqualError(t, err, "github unreachable")
	})
}

func TestService_Apply(t *testing.T) {
	const original = `# outer config
[build]
aqua_packages = [
  "example/one@v1.0.0", # pinned for CI
  'example/two@2.0.0',
]
`

	t.Run("rewrites changed entries and keeps comments and formatting", func(t *testing.T) {
		// Arrange
		path := writeRC(t, t.TempDir(), original)
		plan := Plan{Files: []FileBumps{{Path: path, Bumps: []Bump{
			{Package: "example/one", Current: "v1.0.0", Latest: "v1.2.0"},
			{Package: "example/two", Current: "2.0.0", Latest: "2.0.0"},
		}}}}

		// Act
		err := New(&fakeDocker{}).Apply(plan)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, `# outer config
[build]
aqua_packages = [
  "example/one@v1.2.0", # pinned for CI
  'example/two@2.0.0',
]
`, readFile(t, path))
	})

	t.Run("an update that fails validation leaves the file untouched", func(t *testing.T) {
		// Arrange
		path := writeRC(t, t.TempDir(), original)
		plan := Plan{Files: []FileBumps{{Path: path, Bumps: []Bump{
			{Package: "example/one", Current: "v1.0.0", Latest: "v1 2"},
		}}}}

		// Act
		err := New(&fakeDocker{}).Apply(plan)

		// Assert
		require.EqualError(t, err, "not writing the update: "+path+`: invalid [build] aqua_packages entry "example/one@v1 2": must be <owner>/<name>@<version>`)
		assert.Equal(t, original, readFile(t, path))
	})

	t.Run("a file without changes isn't read or written", func(t *testing.T) {
		// Arrange
		missing := filepath.Join(t.TempDir(), ".agenticrc.toml")
		plan := Plan{Files: []FileBumps{{Path: missing, Bumps: []Bump{
			{Package: "example/one", Current: "v1.0.0", Latest: "v1.0.0"},
		}}}}

		// Act
		err := New(&fakeDocker{}).Apply(plan)

		// Assert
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
			plan: Plan{Files: []FileBumps{{Bumps: []Bump{{Current: "v1", Latest: "v1"}}}, {Bumps: []Bump{{Current: "v1", Latest: "v2"}}}}},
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

func Test_matchPrefix(t *testing.T) {
	for _, tc := range []struct {
		name    string
		current string
		latest  string
		want    string
	}{
		{name: "v entry keeps a v latest", current: "v1.0.0", latest: "v1.1.0", want: "v1.1.0"},
		{name: "v entry gets a v added", current: "v1.0.0", latest: "1.1.0", want: "v1.1.0"},
		{name: "bare entry gets the v dropped", current: "1.0.0", latest: "v1.1.0", want: "1.1.0"},
		{name: "bare entry keeps a bare latest", current: "1.0.0", latest: "1.1.0", want: "1.1.0"},
		{name: "non-numeric latest stays as is", current: "v1.0.0", latest: "release-2", want: "release-2"},
		{name: "a word starting with v isn't a prefix", current: "1.0.0", latest: "version2", want: "version2"},
		{name: "no latest keeps the current version", current: "v1.0.0", want: "v1.0.0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			result := matchPrefix(tc.current, tc.latest)

			// Assert
			assert.Equal(t, tc.want, result)
		})
	}
}

func Test_rewrite(t *testing.T) {
	t.Run("replaces only the exact quoted entry", func(t *testing.T) {
		// Arrange
		text := `["example/one@1.2", "example/one@1.2.3", 'example/one@1.2']`
		bumps := []Bump{{Package: "example/one", Current: "1.2", Latest: "1.4"}}

		// Act
		result, err := rewrite(text, bumps)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, `["example/one@1.4", "example/one@1.2.3", 'example/one@1.4']`, result)
	})

	t.Run("a changed entry missing from the text is an error", func(t *testing.T) {
		// Arrange
		bumps := []Bump{{Package: "example/one", Current: "1.2", Latest: "1.4"}}

		// Act
		_, err := rewrite(`["example/one@1.3"]`, bumps)

		// Assert
		require.EqualError(t, err, "aqua package example/one@1.2 not found; did the file change?")
	})
}
