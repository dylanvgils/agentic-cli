package update

import (
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/infra/version"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker/dockertest"
	"github.com/stretchr/testify/assert"
)

func Test_Service_latestToolVersion(t *testing.T) {
	claude := claudeTool()
	source := claude.Build.LatestVersion

	for _, tc := range []struct {
		name       string
		src        version.Source
		latest     string
		installed  string
		wantLatest string
		wantNewer  bool
		wantOK     bool
		wantCalls  int
	}{
		{
			name:   "empty installed version returns not ok",
			src:    source,
			latest: "1.2.3",
		},
		{
			name:      "no source returns not ok",
			installed: "1.2.3",
		},
		{
			name:      "fetch error returns not ok",
			src:       source,
			installed: "1.2.3",
			wantCalls: 1,
		},
		{
			name:       "matching versions returns ok and not newer",
			src:        source,
			latest:     "v1.2.3\n",
			installed:  "1.2.3",
			wantLatest: "1.2.3",
			wantOK:     true,
			wantCalls:  1,
		},
		{
			name:       "newer version returns ok and newer with normalized latest",
			src:        source,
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
			svc := newTestService(t, &dockertest.Fake{}, upstream)

			// Act
			latest, newer, ok := svc.latestToolVersion(tc.src, tc.installed)

			// Assert
			assert.Equal(t, tc.wantLatest, latest)
			assert.Equal(t, tc.wantNewer, newer)
			assert.Equal(t, tc.wantOK, ok)
			assert.Equal(t, tc.wantCalls, upstream.calls)
		})
	}
}
