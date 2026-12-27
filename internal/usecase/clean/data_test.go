package clean

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams/iostreamstest"
	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker/dockertest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestService_Resolve_data(t *testing.T) {
	for _, tc := range []struct {
		name        string
		scope       Scope
		wantTargets []Target
		wantData    []string
		wantErr     string
	}{
		{
			name: "known tool with data resolves to its image and data",
			scope: Scope{
				Tool:      "claude",
				Namespace: "agentic",
				Data:      true,
			},
			wantTargets: []Target{{Label: "agentic-claude", Tool: "claude", Image: "agentic-claude"}},
			wantData:    []string{"claude"},
		},
		{
			name: "known tool without data resolves to its image alone",
			scope: Scope{
				Tool:      "copilot",
				Namespace: "agentic",
				Data:      true,
			},
			wantTargets: []Target{{Label: "agentic-copilot", Tool: "copilot", Image: "agentic-copilot"}},
		},
		{
			name: "unknown tool with data resolves to its data alone",
			scope: Scope{
				Tool:      "removed",
				Namespace: "agentic",
				Data:      true,
			},
			wantData: []string{"removed"},
		},
		{
			name: "unknown tool without data is refused",
			scope: Scope{
				Tool:      "nonexistent",
				Namespace: "agentic",
				Data:      true,
			},
			wantErr: "unknown tool",
		},
		{
			name: "tool name reaching outside the tools dir is refused",
			scope: Scope{
				Tool:      "../tools",
				Namespace: "agentic",
				Data:      true,
			},
			wantErr: "unknown tool",
		},
		{
			name: "bare all resolves every data dir",
			scope: Scope{
				All:  true,
				Data: true,
			},
			wantData: []string{"claude", "removed"},
		},
		{
			name: "all with a tool resolves only its data",
			scope: Scope{
				All:  true,
				Tool: "removed",
				Data: true,
			},
			wantData: []string{"removed"},
		},
		{
			name: "all with a tool name reaching outside the tools dir resolves to nothing",
			scope: Scope{
				All:  true,
				Tool: "..",
				Data: true,
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			home := t.TempDir()
			writeDataFile(t, home, "claude")
			writeDataFile(t, home, "removed")
			toolsDir := filepath.Join(home, tools.ToolsDirName)
			require.NoError(t, os.WriteFile(filepath.Join(toolsDir, "notes.txt"), nil, 0o600))
			svc := New(home, &dockertest.Fake{}, builtinRegistry(), fakeRuns{})

			// Act
			plan, err := svc.Resolve(tc.scope)

			// Assert
			if tc.wantErr != "" {
				require.ErrorContains(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.wantTargets, plan.Targets)
			assert.Equal(t, tc.wantData, plan.Data)
		})
	}
}

func TestService_DataTools(t *testing.T) {
	t.Run("returns nothing without a tools dir", func(t *testing.T) {
		// Arrange
		svc := New(t.TempDir(), &dockertest.Fake{}, builtinRegistry(), fakeRuns{})

		// Act
		got, err := svc.DataTools()

		// Assert
		require.NoError(t, err)
		assert.Empty(t, got)
	})
}

func TestService_Apply_data(t *testing.T) {
	t.Run("removes the data dirs and keeps those of running tools", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		writeDataFile(t, home, "claude")
		writeDataFile(t, home, "removed")
		svc := New(home, &dockertest.Fake{}, builtinRegistry(), fakeRuns{tools: map[string]bool{"claude": true}})
		plan := Plan{Data: []string{"claude", "removed"}}

		// Act
		var err error
		out := iostreamstest.CaptureErr(t, func() { err = svc.Apply(plan) })

		// Assert
		require.NoError(t, err)
		toolsDir := filepath.Join(home, tools.ToolsDirName)
		assert.DirExists(t, filepath.Join(toolsDir, "claude"))
		assert.NoDirExists(t, filepath.Join(toolsDir, "removed"))
		assert.Contains(t, out, "agentic: removing tool data")
		assert.Contains(t, out, "claude (in use, kept)")
		assert.Contains(t, out, "=> removed")
	})

	t.Run("keeps all data when the running tools are unknown", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		writeDataFile(t, home, "claude")
		runs := failingRuns{err: errors.New("msb error")}
		svc := New(home, &dockertest.Fake{}, builtinRegistry(), runs)

		// Act
		var err error
		iostreamstest.CaptureErr(t, func() { err = svc.Apply(Plan{Data: []string{"claude"}}) })

		// Assert
		require.EqualError(t, err, "kept all tool data: msb error")
		assert.DirExists(t, filepath.Join(home, tools.ToolsDirName, "claude"))
	})
}

func Test_Service_removeData(t *testing.T) {
	// Arrange - unknown active runs only matter with data left to remove
	runs := failingRuns{err: errors.New("daemon is down")}
	svc := New(t.TempDir(), &dockertest.Fake{}, builtinRegistry(), runs)
	failures := logging.NewFailures(removalAction, 1)
	failedTools := map[string]bool{"claude": true}

	// Act
	out := iostreamstest.CaptureErr(t, func() {
		svc.removeData(failures, []string{"claude"}, failedTools)
	})

	// Assert
	require.NoError(t, failures.Err())
	assert.Equal(t, "agentic: removing tool data\n=> claude (image not removed, kept)\n", out)
}

// writeDataFile writes a file in tool's data dir under home.
func writeDataFile(t *testing.T, home, tool string) {
	t.Helper()
	dir := filepath.Join(home, tools.ToolsDirName, tool, "data")
	require.NoError(t, os.MkdirAll(dir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "login.json"), []byte("{}"), 0o600))
}
