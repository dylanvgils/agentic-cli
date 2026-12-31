package agentichome

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agentichome/agentichometest"
	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCheckContextTrust(t *testing.T) {
	// contextOf returns approved's docker_context, if any
	contextOf := func(approved Approved) string {
		if approved.Config() == nil {
			return ""
		}
		return approved.Config().DockerContext
	}

	for _, tc := range []struct {
		name          string
		inParent      bool
		dockerContext string
		trustFlag     bool
		trustErr      error
		approveErr    error
		wantErr       string
		wantContext   string
		wantTrust     bool
		wantSettings  [][]string
	}{
		{
			name:          "context set in the dir's own config asks for trust",
			dockerContext: "prod",
			trustErr:      errors.New("directory not trusted"),
			wantErr:       "directory not trusted",
			wantTrust:     true,
		},
		{
			name:          "context set in a parent dir's config asks for approval, not trust, and is returned",
			inParent:      true,
			dockerContext: "prod",
			wantContext:   "prod",
			wantSettings:  [][]string{{"docker_context"}},
		},
		{
			name:          "trusted dir still approves its changed settings",
			dockerContext: "prod",
			trustFlag:     true,
			approveErr:    errors.New("settings not approved"),
			wantErr:       "settings not approved",
			wantSettings:  [][]string{{"docker_context"}},
		},
		{
			name: "config without a context does not ask",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			dir := t.TempDir()
			layerDir := dir
			if tc.inParent {
				dir = filepath.Join(layerDir, "project")
			}
			rc := &agenticrc.Config{DockerContext: tc.dockerContext}
			layer := agenticrc.Layer{Path: filepath.Join(layerDir, ".agenticrc.toml"), Config: rc}
			project := agenticrc.Project{WorkDir: dir, Layers: []agenticrc.Layer{layer}, Config: rc}
			approver := &agentichometest.Approver{TrustErr: tc.trustErr, ApproveErr: tc.approveErr}

			// Act
			approved, err := CheckContextTrust(project, t.TempDir(), tc.trustFlag, approver)

			// Assert
			if tc.wantErr != "" {
				require.EqualError(t, err, tc.wantErr)
			} else {
				require.NoError(t, err)
				assert.Equal(t, tc.wantContext, contextOf(approved))
			}
			assert.Equal(t, tc.wantTrust, len(approver.TrustAsked) == 1, "asked to trust the dir")
			assert.Equal(t, tc.wantSettings, approver.SettingsAsked)
		})
	}
}

func TestCheckContextTrust_removedContext(t *testing.T) {
	const withContext = "namespace = \"example\"\ndocker_context = \"prod\"\n"

	for _, tc := range []struct {
		name  string
		after string
		want  [][]string
	}{
		{
			name: "removed file asks",
			want: [][]string{{"namespace", "docker_context"}},
		},
		{
			name:  "removed key asks",
			after: "namespace = \"example\"\n",
			want:  [][]string{{"docker_context"}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			dir, toolHome := t.TempDir(), t.TempDir()
			path := writeFile(t, dir, ".agenticrc.toml", withContext)
			checkDir(t, dir, toolHome, agenticrc.PhaseAny)
			require.NoError(t, os.Remove(path))
			if tc.after != "" {
				writeFile(t, dir, ".agenticrc.toml", tc.after)
			}
			project, err := agenticrc.Load(dir)
			require.NoError(t, err)
			approver := &agentichometest.Approver{}

			// Act
			_, err = CheckContextTrust(project, toolHome, false, approver)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tc.want, approver.SettingsAsked)
		})
	}
}

func TestCheckContextTrust_root(t *testing.T) {
	for _, tc := range []struct {
		name     string
		approved bool
		want     [][]string
	}{
		{
			name: "new root asks, as it can hide an outer context",
			want: [][]string{{"root"}},
		},
		{
			name:     "approved root doesn't ask",
			approved: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			dir, toolHome := t.TempDir(), t.TempDir()
			writeFile(t, dir, ".agenticrc.toml", "root = true\n")
			if tc.approved {
				checkDir(t, dir, toolHome, agenticrc.PhaseAny)
			}
			project, err := agenticrc.Load(dir)
			require.NoError(t, err)
			approver := &agentichometest.Approver{}

			// Act
			_, err = CheckContextTrust(project, toolHome, false, approver)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tc.want, approver.SettingsAsked)
		})
	}
}

func TestCheckTrust(t *testing.T) {
	for _, tc := range []struct {
		name        string
		trusted     bool
		trustFlag   bool
		trustErr    error
		wantErr     string
		wantAsked   bool
		wantTrusted bool
	}{
		{
			name:        "already trusted skips prompt",
			trusted:     true,
			wantTrusted: true,
		},
		{
			name:        "trust flag trusts without prompting",
			trustFlag:   true,
			wantTrusted: true,
		},
		{
			name:        "approved prompt trusts dir",
			wantAsked:   true,
			wantTrusted: true,
		},
		{
			name:      "refused prompt returns its error and saves nothing",
			trustErr:  errors.New("directory not trusted"),
			wantErr:   "directory not trusted",
			wantAsked: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			toolHome := t.TempDir()
			dir, err := filepath.EvalSymlinks(t.TempDir())
			require.NoError(t, err)
			if tc.trusted {
				require.NoError(t, (&State{}).Trust(dir, toolHome))
			}
			truster := &agentichometest.Approver{TrustErr: tc.trustErr}

			// Act
			err = CheckTrust(dir, toolHome, tc.trustFlag, truster)

			// Assert
			if tc.wantErr != "" {
				require.EqualError(t, err, tc.wantErr)
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, tc.wantAsked, len(truster.TrustAsked) == 1, "asked to trust the dir")
			state, err := LoadState(toolHome)
			require.NoError(t, err)
			assert.Equal(t, tc.wantTrusted, state.IsTrusted(dir))
		})
	}
}
