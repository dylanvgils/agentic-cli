package update

import (
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/image/layers"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker/dockertest"
	"github.com/stretchr/testify/assert"
)

func Test_Service_latestToolVersion(t *testing.T) {
	withSource := builtinRegistry()
	withoutSource := tools.NewRegistry(tools.Tool{Name: "claude"})

	for _, tc := range []struct {
		name       string
		registry   *tools.Registry
		latest     string
		installed  string
		wantLatest string
		wantNewer  bool
		wantOK     bool
		wantCalls  int
	}{
		{
			name:     "empty installed version returns not ok",
			registry: withSource,
			latest:   "1.2.3",
		},
		{
			name:      "no source returns not ok",
			registry:  withoutSource,
			installed: "1.2.3",
		},
		{
			name:      "fetch error returns not ok",
			registry:  withSource,
			installed: "1.2.3",
			wantCalls: 1,
		},
		{
			name:       "matching versions returns ok and not newer",
			registry:   withSource,
			latest:     "v1.2.3\n",
			installed:  "1.2.3",
			wantLatest: "1.2.3",
			wantOK:     true,
			wantCalls:  1,
		},
		{
			name:       "newer version returns ok and newer with normalized latest",
			registry:   withSource,
			latest:     "v9.9.9\n",
			installed:  "claude 1.2.3",
			wantLatest: "9.9.9",
			wantNewer:  true,
			wantOK:     true,
			wantCalls:  1,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			upstream := &fakeUpstream{latest: tc.latest}
			set := layers.Builtin()
			svc := New(&dockertest.Fake{}, upstream, tc.registry, set, t.TempDir())

			// Act
			latest, newer, ok := svc.latestToolVersion("claude", tc.installed)

			// Assert
			assert.Equal(t, tc.wantLatest, latest)
			assert.Equal(t, tc.wantNewer, newer)
			assert.Equal(t, tc.wantOK, ok)
			assert.Equal(t, tc.wantCalls, upstream.calls)
		})
	}
}
