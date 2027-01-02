package cli

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/dylanvgils/agentic-cli/internal/image/sidecars"
	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams/iostreamstest"
	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
	"github.com/dylanvgils/agentic-cli/internal/network/proxy"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker/dockertest"
	"github.com/dylanvgils/agentic-cli/internal/runtime/microsandbox/microsandboxtest"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_runProxyBuildOrUpdate(t *testing.T) {
	for _, tc := range []struct {
		name        string
		run         func(*cobra.Command, []string) error
		cmd         *cobra.Command
		noCacheFlag bool
		wantNoCache bool
	}{
		{name: "build does not force no-cache by default", run: runProxyBuild, cmd: proxyBuildCmd},
		{
			name:        "build --no-cache forces a fresh build",
			run:         runProxyBuild,
			cmd:         proxyBuildCmd,
			noCacheFlag: true,
			wantNoCache: true,
		},
		{name: "update always forces no-cache", run: runProxyUpdate, cmd: proxyUpdateCmd, wantNoCache: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			logBuf := iostreamstest.StubErr(t)
			var capturedOpts sidecars.BuildOptions
			stubDocker(t, &dockertest.Fake{BuildProxyImageFn: func(_, _, _ string, opts sidecars.BuildOptions) error {
				capturedOpts = opts
				return nil
			}})
			if tc.noCacheFlag {
				stubFlag(t, tc.cmd, "no-cache", "true")
			}

			// Act
			err := tc.run(tc.cmd, nil)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tc.wantNoCache, capturedOpts.NoCache)
			assert.Contains(t, logBuf.String(), "agentic-proxy")
		})
	}

	t.Run("dry run prints dockerfile and skips build", func(t *testing.T) {
		// Arrange
		var built bool
		stubDocker(t, &dockertest.Fake{BuildProxyImageFn: func(_, _, _ string, _ sidecars.BuildOptions) error {
			built = true
			return nil
		}})
		stubFlag(t, proxyBuildCmd, "dry-run", "true")

		// Act
		out := iostreamstest.CaptureOut(t, func() {
			err := runProxyBuild(proxyBuildCmd, nil)
			require.NoError(t, err)
		})

		// Assert
		assert.False(t, built)
		assert.Contains(t, out, "FROM")
	})
}

func Test_runProxyClean(t *testing.T) {
	// Keep a host msb out of the test
	stubMicrosandbox(t, &microsandboxtest.Fake{})
	proxyContainer := &docker.ContainerInfo{
		Name:  "agentic-proxy-abc",
		Image: sidecars.ProxyImage,
	}

	for _, tc := range []struct {
		name        string
		running     []*docker.ContainerInfo
		wantCleaned []string
		wantLog     string
	}{
		{
			name:        "removes the unused image",
			wantCleaned: []string{sidecars.ProxyImage},
			wantLog:     "agentic: removing agentic-proxy\n=> agentic-proxy\n",
		},
		{
			name:    "keeps the image an active run uses",
			running: []*docker.ContainerInfo{proxyContainer},
			wantLog: "agentic: removing agentic-proxy\n=> agentic-proxy (in use, kept)\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			logBuf := iostreamstest.StubErr(t)
			var cleaned []string
			stubDocker(t, &dockertest.Fake{
				ListRunningContainersFn: func() ([]*docker.ContainerInfo, error) { return tc.running, nil },
				CleanImageFn:            func(image string) error { cleaned = append(cleaned, image); return nil },
			})

			// Act
			err := runProxyClean(proxyCleanCmd, nil)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tc.wantCleaned, cleaned)
			assert.Equal(t, tc.wantLog, logBuf.String())
		})
	}
}

func Test_runProxyLog(t *testing.T) {
	t.Run("no run with a proxy log says so", func(t *testing.T) {
		// Arrange
		withTempToolHome(t)
		buf := iostreamstest.StubCombined(t)

		// Act
		err := runProxyLog(proxyLogCmd, nil)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, "agentic: no run has a proxy log\n", buf.String())
	})

	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{
			name: "reports the latest run by default",
			want: "0123456789ab",
		},
		{
			name: "reports the given run",
			args: []string{"ba9876543210"},
			want: "ba9876543210",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			withTempToolHome(t)
			writeProxyLog(t)
			older := logging.Dir(toolHome, "ba9876543210", time.Now().Add(-time.Hour))
			require.NoError(t, os.MkdirAll(older, 0o750))
			require.NoError(t, os.WriteFile(filepath.Join(older, proxy.LogFileName), []byte("{}\n"), 0o600))
			buf := iostreamstest.StubCombined(t)

			// Act
			err := runProxyLog(proxyLogCmd, tc.args)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, "agentic: the proxy flagged nothing in run "+tc.want+" (1 request)\n", buf.String())
		})
	}

	t.Run("an unknown run is an error", func(t *testing.T) {
		// Arrange
		withTempToolHome(t)
		logs := filepath.Join(toolHome, logging.DirName)

		// Act
		err := runProxyLog(proxyLogCmd, []string{"ba9876543210"})

		// Assert
		assert.EqualError(t, err, "no run ba9876543210 in "+logs+"; logs are removed after log_retention_days")
	})
}
