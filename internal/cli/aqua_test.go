package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams/iostreamstest"
	"github.com/dylanvgils/agentic-cli/internal/usecase/aquaupdate"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_runAquaUpdate(t *testing.T) {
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
			wantAbsent: "wrote nothing",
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
			stubDocker(t, &fakeDocker{aquaUpdate: func(string, string) (string, string, error) {
				return tools.AquaConfig([]string{"example/tool@" + tc.latest}), "", nil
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

func Test_confirmAquaUpdate(t *testing.T) {
	for _, tc := range []struct {
		name   string
		yes    bool
		dryRun bool
		want   bool
	}{
		{name: "--dry-run never writes, even with --yes", yes: true, dryRun: true},
		{name: "--yes writes without asking", yes: true, want: true},
		{name: "a declined prompt writes nothing"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange - empty stdin declines whether or not the test runs on a terminal
			iostreamstest.StubIn(t, "")
			iostreamstest.StubErr(t)

			// Act
			result := confirmAquaUpdate(newTestAquaUpdateCmd(tc.yes, tc.dryRun))

			// Assert
			assert.Equal(t, tc.want, result)
		})
	}
}

func Test_printAquaPlan(t *testing.T) {
	for _, tc := range []struct {
		name string
		plan aquaupdate.Plan
		want string
	}{
		{
			name: "without files says there's nothing to check",
			plan: aquaupdate.Plan{Warnings: []string{"WARN could not look up"}},
			want: "agentic: warning: WARN could not look up\nagentic: no aqua packages to check\n",
		},
		{
			name: "everything at latest prints the table, then says so",
			plan: aquaupdate.Plan{Files: []aquaupdate.FileBumps{{
				Path:  "/example.test/.agenticrc.toml",
				Bumps: []aquaupdate.Bump{{Package: "example/one", Current: "v1.0.0", Latest: "v1.0.0"}},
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
	file := aquaupdate.FileBumps{
		Path: "/example.test/.agenticrc.toml",
		Bumps: []aquaupdate.Bump{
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
