package update

import (
	"errors"
	"testing"
	"time"

	"github.com/dylanvgils/agentic-cli/internal/config/agentichome"
	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/image/tool"
	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams/iostreamstest"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker/dockertest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestService_Offer(t *testing.T) {
	built := dockertest.InspectReturns(&docker.ImageInfo{Version: "1.2.3"}, nil)
	enabled := true
	disabled := false

	for _, tc := range []struct {
		name         string
		checkUpdates *bool
		wantFetched  bool
	}{
		{name: "check_updates false skips the check", checkUpdates: &disabled},
		{name: "unset check_updates runs the check", wantFetched: true},
		{name: "check_updates true runs the check", checkUpdates: &enabled, wantFetched: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			upstream := &fakeUpstream{latest: "1.2.3", ok: true}
			project := agenticrc.Project{Config: &agenticrc.Config{Run: agenticrc.Run{CheckUpdates: tc.checkUpdates}}}

			// Act
			err := newTestService(t, &dockertest.Fake{
				InspectImageFn: built,
			}, upstream).Offer(tool.Tool{Name: "claude"}, "agentic-claude", project, &fakePrompter{})

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tc.wantFetched, upstream.calls > 0)
		})
	}

	t.Run("rebuilds the image when confirmed", func(t *testing.T) {
		// Arrange
		d := &dockertest.Fake{InspectImageFn: built}
		builds := stubBuilds(d, nil)
		prompter := &fakePrompter{accept: true}

		// Act
		var err error
		iostreamstest.CaptureErr(t, func() {
			err = newTestService(t, d, &fakeUpstream{
				latest: "1.3.0",
				newer:  true,
				ok:     true,
			}).Offer(tool.Tool{Name: "claude"}, "agentic-claude", emptyProject(), prompter)
		})

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []string{"claude 1.2.3 -> 1.3.0"}, prompter.offered)
		assert.Equal(t, []string{"agentic-claude"}, builds.images)
	})

	t.Run("returns a formatted error when the rebuild fails", func(t *testing.T) {
		// Arrange
		d := &dockertest.Fake{InspectImageFn: built}
		stubBuilds(d, errors.New("build failed"))

		// Act
		var err error
		iostreamstest.CaptureErr(t, func() {
			err = newTestService(t, d, &fakeUpstream{
				latest: "1.3.0",
				newer:  true,
				ok:     true,
			}).Offer(tool.Tool{Name: "claude"}, "agentic-claude", emptyProject(), &fakePrompter{
				accept: true,
			})
		})

		// Assert
		assert.EqualError(t, err, "update failed: build failed - run: agentic update claude")
	})

	t.Run("doesn't rebuild when declined", func(t *testing.T) {
		// Arrange
		d := &dockertest.Fake{InspectImageFn: built}
		builds := stubBuilds(d, nil)

		// Act
		err := newTestService(t, d, &fakeUpstream{
			latest: "1.3.0",
			newer:  true,
			ok:     true,
		}).Offer(tool.Tool{Name: "claude"}, "agentic-claude", emptyProject(), &fakePrompter{})

		// Assert
		require.NoError(t, err)
		assert.Empty(t, builds.images)
	})
}

func Test_Service_fetchIfDue(t *testing.T) {
	built := dockertest.InspectReturns(&docker.ImageInfo{Version: "1.2.3"}, nil)

	for _, tc := range []struct {
		name        string
		checkedAgo  time.Duration
		inspect     func(string) (*docker.ImageInfo, error)
		upstream    *fakeUpstream
		wantFetched bool
		wantSaved   bool
	}{
		{
			name:       "within the interval skips the fetch",
			checkedAgo: time.Hour,
			inspect:    built,
		},
		{
			name:    "missing image skips the fetch",
			inspect: dockertest.InspectReturns(nil, nil),
		},
		{
			name:    "inspect error skips the fetch",
			inspect: dockertest.InspectReturns(nil, errors.New("docker error")),
		},
		{
			name:        "failed fetch saves no timestamp, so the next run retries",
			inspect:     built,
			wantFetched: true,
		},
		{
			name:        "up-to-date tool saves the timestamp",
			inspect:     built,
			upstream:    &fakeUpstream{latest: "1.2.3", ok: true},
			wantFetched: true,
			wantSaved:   true,
		},
	} {
		t.Run(tc.name+" and returns not ok", func(t *testing.T) {
			// Arrange
			home := t.TempDir()
			if tc.checkedAgo != 0 {
				state := &agentichome.State{LastToolVersionCheck: map[string]time.Time{"claude": time.Now().Add(-tc.checkedAgo)}}
				require.NoError(t, state.Save(home))
			}
			upstream := tc.upstream
			if upstream == nil {
				upstream = &fakeUpstream{}
			}
			before := time.Now()

			// Act
			_, _, ok := New(&dockertest.Fake{InspectImageFn: tc.inspect}, upstream, testRegistry(), home).fetchIfDue(tool.Tool{Name: "claude"}, "agentic-claude")

			// Assert
			assert.False(t, ok)
			assert.Equal(t, tc.wantFetched, upstream.calls > 0)
			state, err := agentichome.LoadState(home)
			require.NoError(t, err)
			assert.Equal(t, tc.wantSaved, state.LastToolVersionCheck["claude"].After(before))
		})
	}

	t.Run("newer upstream version saves the timestamp and returns both versions", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		before := time.Now()

		// Act
		installed, latest, ok := New(&dockertest.Fake{
			InspectImageFn: built,
		}, &fakeUpstream{
			latest: "1.3.0",
			newer:  true,
			ok:     true,
		}, testRegistry(), home).fetchIfDue(tool.Tool{Name: "claude"}, "agentic-claude")

		// Assert
		require.True(t, ok)
		assert.Equal(t, "1.2.3", installed)
		assert.Equal(t, "1.3.0", latest)
		state, err := agentichome.LoadState(home)
		require.NoError(t, err)
		assert.True(t, state.LastToolVersionCheck["claude"].After(before))
	})
}

func Test_shouldCheck(t *testing.T) {
	for _, tc := range []struct {
		name string
		last map[string]time.Time
		want bool
	}{
		{name: "never checked returns true", want: true},
		{name: "recently checked returns false", last: map[string]time.Time{"claude": time.Now().Add(-1 * time.Hour)}},
		{
			name: "past interval returns true",
			last: map[string]time.Time{"claude": time.Now().Add(-7 * time.Hour)},
			want: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			result := shouldCheck(tc.last, "claude")

			// Assert
			assert.Equal(t, tc.want, result)
		})
	}
}
