package tools

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/image/buildsteps/scripttest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeCommands log each call to TEST_LOG; installing TEST_FAIL_INSTALL and removing TEST_FAIL_REMOVE fail.
const fakeCommands = `
deregister_first="$TEST_DEREGISTER_FIRST"
list_local_marketplaces() {
  printf '%s\n' "$TEST_LIST"
}
list_enabled_plugins() {
  echo "enabled@acme-manifest"
}
tool_add_marketplace() {
  echo "add $1" >> "$TEST_LOG"
}
tool_remove_marketplace() {
  echo "remove $1" >> "$TEST_LOG"
  echo "tool output"
  [[ "$1" != "$TEST_FAIL_REMOVE" ]]
}
tool_install_plugin() {
  echo "install $1" >> "$TEST_LOG"
  [[ "$1" != "$TEST_FAIL_INSTALL" ]]
}
`

// replacingCommands share one manifest name, so adding a marketplace replaces the registered one.
const replacingCommands = `
deregister_first=false
registered="$TEST_REGISTERED"
list_local_marketplaces() {
  printf 'shared\t%s\n' "$registered"
}
tool_add_marketplace() {
  registered="$1"
  echo "add $1"
}
`

func TestMarketplacesScript(t *testing.T) {
	home := t.TempDir()
	marketplaces := filepath.Join(home, "marketplaces")
	require.NoError(t, os.MkdirAll(filepath.Join(marketplaces, "acme"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(marketplaces, "team"), 0o755))
	registered := strings.Join([]string{
		"acme-manifest\t" + marketplaces + "/acme",
		"team-manifest\t" + marketplaces + "/team",
	}, "\n")
	unmounted := strings.Join([]string{
		"gone-manifest\t" + marketplaces + "/test-gone",
		"test-other\t/test-elsewhere/test-other",
	}, "\n")

	for _, tc := range []struct {
		name         string
		list         string
		marketplaces string
		plugins      string
		fail         string
		failRemove   string
		removeFirst  bool
		wantCalls    string
		wantStderr   string
	}{
		{
			name:         "adds mounted marketplaces and removes our unmounted ones",
			list:         unmounted,
			marketplaces: "acme,test-missing,team",
			wantCalls:    "add " + marketplaces + "/acme\nadd " + marketplaces + "/team\nremove gone-manifest\n",
			wantStderr:   "removed marketplace test-gone and its plugins: not configured for this project\n",
		},
		{
			name:         "skips a registered marketplace",
			list:         "acme-manifest\t" + marketplaces + "/acme",
			marketplaces: "acme,team",
			wantCalls:    "add " + marketplaces + "/team\n",
		},
		{
			name:         "removes unmounted marketplaces first for a tool that needs it",
			list:         unmounted,
			marketplaces: "acme",
			removeFirst:  true,
			wantCalls:    "remove gone-manifest\nadd " + marketplaces + "/acme\n",
			wantStderr:   "removed marketplace test-gone and its plugins: not configured for this project\n",
		},
		{
			name:       "warns about a failed removal",
			list:       unmounted,
			failRemove: "gone-manifest",
			wantCalls:  "remove gone-manifest\n",
			wantStderr: "warning: failed to deregister marketplace gone-manifest\n",
		},
		{
			name:      "installs plugins by their manifest name",
			list:      registered,
			plugins:   "acme/new,team/lint",
			wantCalls: "install new@acme-manifest\ninstall lint@team-manifest\n",
		},
		{
			name:      "skips an enabled plugin",
			list:      registered,
			plugins:   "acme/enabled,acme/new",
			wantCalls: "install new@acme-manifest\n",
		},
		{
			name:       "warns about a failed install and installs the next plugin",
			list:       registered,
			plugins:    "acme/broken,acme/new",
			fail:       "broken@acme-manifest",
			wantCalls:  "install broken@acme-manifest\ninstall new@acme-manifest\n",
			wantStderr: "warning: failed to install plugin acme/broken\n",
		},
		{
			name:       "warns about an unregistered marketplace and installs the next plugin",
			list:       registered,
			plugins:    "missing/dev,acme/new",
			wantCalls:  "install new@acme-manifest\n",
			wantStderr: "warning: failed to install plugin missing/dev: marketplace not registered, or replaced by one with the same name\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			log := filepath.Join(t.TempDir(), "calls.log")
			script := scripttest.Script{
				Text: MarketplacesScript(fakeCommands),
				Vars: MarketplacesVars(),
				Env: []string{
					"PATH=/usr/bin:/bin",
					"HOME=" + home,
					"TEST_LOG=" + log,
					"TEST_LIST=" + tc.list,
					"TEST_FAIL_INSTALL=" + tc.fail,
					"TEST_FAIL_REMOVE=" + tc.failRemove,
					"TEST_DEREGISTER_FIRST=" + strconv.FormatBool(tc.removeFirst),
					"AGENTIC_MARKETPLACES=" + tc.marketplaces,
					"AGENTIC_MARKETPLACE_PLUGINS=" + tc.plugins,
				},
			}

			// Act
			stdout, stderr := scripttest.Run(t, script)

			// Assert
			calls, err := os.ReadFile(log)
			require.NoError(t, err)
			assert.Equal(t, tc.wantCalls, string(calls))
			assert.Empty(t, stdout)
			assert.Equal(t, tc.wantStderr, stderr)
		})
	}
}

func TestMarketplacesScript_sharedManifestName(t *testing.T) {
	home := t.TempDir()
	first := filepath.Join(home, "marketplaces", "first")
	last := filepath.Join(home, "marketplaces", "last")
	require.NoError(t, os.MkdirAll(first, 0o755))
	require.NoError(t, os.MkdirAll(last, 0o755))

	for _, registered := range []string{first, last} {
		t.Run("the last one wins when registered is "+filepath.Base(registered), func(t *testing.T) {
			// Arrange
			script := scripttest.Script{
				Text: MarketplacesScript(replacingCommands),
				Vars: MarketplacesVars(),
				Env: []string{
					"PATH=/usr/bin:/bin",
					"HOME=" + home,
					"TEST_REGISTERED=" + registered,
					"AGENTIC_MARKETPLACES=first,last",
				},
			}

			// Act
			stdout, stderr := scripttest.Run(t, script)

			// Assert
			lines := strings.Split(strings.TrimSpace(stdout), "\n")
			assert.Equal(t, "add "+last, lines[len(lines)-1])
			assert.Empty(t, stderr)
		})
	}
}
