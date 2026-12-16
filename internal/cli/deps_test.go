package cli

import (
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/image/sidecars"
	"github.com/dylanvgils/agentic-cli/internal/image/toolimage"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
	"github.com/dylanvgils/agentic-cli/internal/runtime/microsandbox"
	"github.com/dylanvgils/agentic-cli/internal/usecase/watch"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	_ dockerAPI = (*docker.Client)(nil)
	_ msbAPI    = (*microsandbox.Client)(nil)
)

func Test_spawnedWatchdogs_For(t *testing.T) {
	// Act
	got := spawnedWatchdogs{}.For("prod")

	// Assert
	assert.Equal(t, watch.NewSpawner(watchCmdName, "prod"), got)
}

func Test_addCustomTools(t *testing.T) {
	for _, tc := range []struct {
		name      string
		tool      string
		wantErr   string
		wantNames []string
	}{
		{
			name:      "adds the stored tools",
			tool:      "testtool",
			wantNames: []string{"claude", "copilot", "opencode", "pi", "testtool"},
		},
		{
			name:      "a stored tool under a built-in name is skipped",
			tool:      "claude",
			wantErr:   `tool "claude" is built in and can't be redefined`,
			wantNames: []string{"claude", "copilot", "opencode", "pi"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			storeCustomTool(t, tc.tool)

			// Act
			err := addCustomTools()

			// Assert
			if tc.wantErr != "" {
				require.EqualError(t, err, tc.wantErr)
			} else {
				require.NoError(t, err)
			}
			names := toolRegistry.Names()
			assert.Equal(t, tc.wantNames, names)
		})
	}
}

func Test_reservedToolNames(t *testing.T) {
	for _, name := range []string{
		sidecars.ProxyImageSuffix,
		sidecars.DindImageSuffix,
		sidecars.AquaImageSuffix,
		toolimage.DockerdImageSuffix,
	} {
		t.Run(name, func(t *testing.T) {
			// Act
			err := agenticrc.CheckToolName(name)

			// Assert
			require.Error(t, err)
		})
	}
}
