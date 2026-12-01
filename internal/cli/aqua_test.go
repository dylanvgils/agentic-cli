package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams/iostreamstest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_runAquaUpdate(t *testing.T) {
	const original = "root = true\n[build]\naqua_packages = [\"example/tool@v1.0.0\"] # pinned\n"
	const updated = "root = true\n[build]\naqua_packages = [\"example/tool@v1.1.0\"] # pinned\n"
	newer := &fakeDocker{aquaUpdate: func(string, string) (string, string, error) {
		return tools.AquaConfig([]string{"example/tool@v1.1.0"}), "", nil
	}}

	for _, tc := range []struct {
		name     string
		yes      bool
		dryRun   bool
		wantFile string
	}{
		{name: "--yes writes the update", yes: true, wantFile: updated},
		{name: "--dry-run only shows the update", yes: true, dryRun: true, wantFile: original},
		{name: "a declined prompt writes nothing", wantFile: original},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange - empty stdin declines whether or not the test runs on a terminal
			iostreamstest.StubIn(t, "")
			iostreamstest.StubErr(t)
			withTempToolHome(t)
			dir := t.TempDir()
			t.Chdir(dir)
			path := filepath.Join(dir, ".agenticrc.toml")
			require.NoError(t, os.WriteFile(path, []byte(original), 0o600))
			stubDocker(t, newer)

			// Act
			var err error
			out := iostreamstest.CaptureOut(t, func() { err = runAquaUpdate(newTestAquaUpdateCmd(tc.yes, tc.dryRun), nil) })

			// Assert
			require.NoError(t, err)
			assert.Contains(t, out, "example/tool  v1.0.0   v1.1.0")
			data, readErr := os.ReadFile(path)
			require.NoError(t, readErr)
			assert.Equal(t, tc.wantFile, string(data))
		})
	}

	t.Run("without aqua packages says so and skips aqua", func(t *testing.T) {
		// Arrange
		logBuf := iostreamstest.StubErr(t)
		withTempToolHome(t)
		dir := t.TempDir()
		t.Chdir(dir)
		require.NoError(t, os.WriteFile(filepath.Join(dir, ".agenticrc.toml"), []byte("root = true\n"), 0o600))
		ran := false
		stubDocker(t, &fakeDocker{aquaUpdate: func(string, string) (string, string, error) {
			ran = true
			return "", "", nil
		}})

		// Act
		err := runAquaUpdate(newTestAquaUpdateCmd(true, false), nil)

		// Assert
		require.NoError(t, err)
		assert.False(t, ran)
		assert.Contains(t, logBuf.String(), "agentic: no aqua packages to check")
	})
}

func Test_runAquaSearch(t *testing.T) {
	listed := &fakeDocker{aquaList: func(string, string) (string, error) {
		return "standard,helm/helm\nstandard,helmfile/helmfile\n", nil
	}}

	t.Run("few matches show a table of pinned entries and descriptions", func(t *testing.T) {
		// Arrange
		iostreamstest.StubErr(t)
		withTempToolHome(t)
		stubDocker(t, listed)
		stubDocker(t, &fakeDocker{aquaDescribe: func(string, string, []string) (string, error) {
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
		stubDocker(t, &fakeDocker{aquaList: func(string, string) (string, error) { return list.String(), nil }})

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
