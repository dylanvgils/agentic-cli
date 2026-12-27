package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/image/sidecars"
	"github.com/dylanvgils/agentic-cli/internal/image/toolimage"
	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams/iostreamstest"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker/dockertest"
	"github.com/dylanvgils/agentic-cli/internal/usecase/aqua"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_runAquaUpdate(t *testing.T) {
	stubSecretStore(t)
	const original = "root = true\n[build]\naqua_packages = [\"example/tool@v1.0.0\"]\n"

	for _, tc := range []struct {
		name       string
		latest     string
		yes        bool
		wantFile   string
		wantLog    string
		wantAbsent string
	}{
		{
			name:       "--yes writes the update and prints the plan",
			latest:     "v1.1.0",
			yes:        true,
			wantFile:   "root = true\n[build]\naqua_packages = [\"example/tool@v1.1.0\"]\n",
			wantLog:    "~ example/tool",
			wantAbsent: "write these updates?",
		},
		{
			name:       "an up-to-date plan writes nothing without asking",
			latest:     "v1.0.0",
			wantFile:   original,
			wantLog:    "every aqua package is at its latest version",
			wantAbsent: "write these updates?",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			iostreamstest.StubIn(t, "")
			logBuf := iostreamstest.StubErr(t)
			withTempToolHome(t)
			dir := t.TempDir()
			t.Chdir(dir)
			path := filepath.Join(dir, ".agenticrc.toml")
			require.NoError(t, os.WriteFile(path, []byte(original), 0o600))
			stubDocker(t, &dockertest.Fake{AquaUpdateFn: func(string) (string, error) {
				return toolimage.AquaConfig([]string{"example/tool@" + tc.latest}) + sidecars.AquaLogMarker + "\n", nil
			}})

			// Act
			err := runAquaUpdate(newTestAquaUpdateCmd(tc.yes, false), nil)

			// Assert
			require.NoError(t, err)
			data, readErr := os.ReadFile(path)
			require.NoError(t, readErr)
			assert.Equal(t, tc.wantFile, string(data))
			assert.Contains(t, logBuf.String(), tc.wantLog)
			assert.NotContains(t, logBuf.String(), tc.wantAbsent)
		})
	}
}

func Test_applyAquaPlan(t *testing.T) {
	bumps := []aqua.Bump{{Package: "example/tool", Current: "v1.0.0", Latest: "v1.1.0"}}
	missing := aqua.FileBumps{Path: filepath.Join(t.TempDir(), "missing.toml"), Bumps: bumps}

	t.Run("a partly failed update still says to rebuild", func(t *testing.T) {
		// Arrange
		logBuf := iostreamstest.StubErr(t)
		path := filepath.Join(t.TempDir(), ".agenticrc.toml")
		require.NoError(t, os.WriteFile(path, []byte("[build]\naqua_packages = [\"example/tool@v1.0.0\"]\n"), 0o600))
		service := aqua.New(&dockertest.Fake{}, githubToken)
		plan := aqua.Plan{Files: []aqua.FileBumps{missing, {Path: path, Bumps: bumps}}}

		// Act
		err := applyAquaPlan(service, plan)

		// Assert
		require.EqualError(t, err, "update failed for "+missing.Path)
		assert.Contains(t, logBuf.String(), "agentic: updated - run: agentic build <tool>")
	})

	t.Run("a failed update says nothing about rebuilding", func(t *testing.T) {
		// Arrange
		logBuf := iostreamstest.StubErr(t)
		service := aqua.New(&dockertest.Fake{}, githubToken)
		plan := aqua.Plan{Files: []aqua.FileBumps{missing}}

		// Act
		err := applyAquaPlan(service, plan)

		// Assert
		require.Error(t, err)
		assert.Empty(t, logBuf.String())
	})
}

func Test_confirmAquaUpdate(t *testing.T) {
	// Arrange
	cmd := newTestAquaUpdateCmd(true, true)

	// Act
	ok, err := confirmAquaUpdate(cmd)

	// Assert - --dry-run wins over --yes
	require.NoError(t, err)
	assert.False(t, ok)
}

func Test_printAquaPlan(t *testing.T) {
	for _, tc := range []struct {
		name string
		plan aqua.Plan
		want string
	}{
		{
			name: "without files says there's nothing to check",
			plan: aqua.Plan{Warnings: []string{"WARN could not look up"}},
			want: "agentic: warning: WARN could not look up\nagentic: no aqua packages to check\n",
		},
		{
			name: "everything at latest prints the table, then says so",
			plan: aqua.Plan{Files: []aqua.FileBumps{{
				Path:  "/example.test/.agenticrc.toml",
				Bumps: []aqua.Bump{{Package: "example/one", Current: "v1.0.0", Latest: "v1.0.0"}},
			}}},
			want: "\n=> /example.test/.agenticrc.toml\n" +
				"     PACKAGE      CURRENT  LATEST\n" +
				"     example/one  v1.0.0   v1.0.0\n" +
				"\nagentic: every aqua package is at its latest version\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			logBuf := iostreamstest.StubErr(t)

			// Act
			err := printAquaPlan(tc.plan)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tc.want, logBuf.String())
		})
	}
}

func Test_printAquaFile(t *testing.T) {
	// Arrange
	logBuf := iostreamstest.StubErr(t)
	file := aqua.FileBumps{
		Path: "/example.test/.agenticrc.toml",
		Bumps: []aqua.Bump{
			{Package: "example/one", Current: "v1.0.0", Latest: "v1.1.0"},
			{Package: "example/other", Current: "2.0.0", Latest: "2.0.0"},
		},
	}

	// Act
	err := printAquaFile(file)

	// Assert
	require.NoError(t, err)
	assert.Equal(t, "\n=> /example.test/.agenticrc.toml\n"+
		"     PACKAGE        CURRENT  LATEST\n"+
		"   ~ example/one    v1.0.0   v1.1.0\n"+
		"     example/other  2.0.0    2.0.0\n", logBuf.String())
}

func Test_runAquaSearch(t *testing.T) {
	stubSecretStore(t)
	listed := &dockertest.Fake{AquaListFn: func(string) (string, error) {
		return "standard,helm/helm\nstandard,helmfile/helmfile\n", nil
	}}

	t.Run("few matches show a table of pinned entries and descriptions", func(t *testing.T) {
		// Arrange
		iostreamstest.StubErr(t)
		withTempToolHome(t)
		stubDocker(t, listed)
		stubDocker(t, &dockertest.Fake{AquaDescribeFn: func(string, []string) (string, error) {
			return "- name: helm/helm@v3.19.0\n  description: Kubernetes package manager\n- name: helmfile/helmfile@[SET PACKAGE VERSION]\n", nil
		}})

		// Act
		var err error
		out := iostreamstest.CaptureOut(t, func() { err = runAquaSearch(newTestAquaSearchCmd(), []string{"helm"}) })

		// Assert
		require.NoError(t, err)
		assert.Equal(t, "PACKAGE            DESCRIPTION\nhelm/helm@v3.19.0  Kubernetes package manager\nhelmfile/helmfile  -\n", out)
	})

	t.Run("many matches list names only and ask to narrow the search", func(t *testing.T) {
		// Arrange
		logBuf := iostreamstest.StubErr(t)
		withTempToolHome(t)
		var list strings.Builder
		for i := range 11 {
			fmt.Fprintf(&list, "standard,example/tool%d\n", i)
		}
		stubDocker(t, &dockertest.Fake{AquaListFn: func(string) (string, error) { return list.String(), nil }})

		// Act
		var err error
		out := iostreamstest.CaptureOut(t, func() { err = runAquaSearch(newTestAquaSearchCmd(), []string{"example"}) })

		// Assert
		require.NoError(t, err)
		assert.Equal(t, 11, strings.Count(out, "example/tool"))
		assert.Equal(t, "agentic: 11 matches - narrow the search to see versions\n\n", logBuf.String())
	})

	t.Run("no match says so", func(t *testing.T) {
		// Arrange
		logBuf := iostreamstest.StubErr(t)
		withTempToolHome(t)
		stubDocker(t, listed)

		// Act
		var err error
		out := iostreamstest.CaptureOut(t, func() { err = runAquaSearch(newTestAquaSearchCmd(), []string{"terraform"}) })

		// Assert
		require.NoError(t, err)
		assert.Empty(t, out)
		assert.Contains(t, logBuf.String(), `agentic: no aqua packages match "terraform"`)
	})
}
