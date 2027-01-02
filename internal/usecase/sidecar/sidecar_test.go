package sidecar

import (
	"fmt"
	"testing"
	"time"

	"github.com/dylanvgils/agentic-cli/internal/image/sidecars"
	"github.com/dylanvgils/agentic-cli/internal/infra/buildinfo"
	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams/iostreamstest"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker/dockertest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEnsure(t *testing.T) {
	for _, tc := range []struct {
		name  string
		proxy bool
		dind  bool
		want  []string
	}{
		{name: "proxy only builds the proxy image", proxy: true, want: []string{sidecars.ProxyImage}},
		{name: "dind only builds the dind image", dind: true, want: []string{sidecars.DindImage}},
		{name: "both enabled builds both images", proxy: true, dind: true, want: []string{sidecars.ProxyImage, sidecars.DindImage}},
		{name: "neither enabled builds nothing"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			iostreamstest.StubErr(t)
			fake, built := recordBuilds()

			// Act
			err := New(fake).Ensure(tc.proxy, tc.dind, "")

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tc.want, built())
		})
	}

	t.Run("proxy build error stops before the dind step", func(t *testing.T) {
		// Arrange
		iostreamstest.StubErr(t)
		fake, built := recordBuilds()
		fake.BuildProxyImageFn = func(string, string, string, sidecars.BuildOptions) error { return fmt.Errorf("proxy build failed") }

		// Act
		err := New(fake).Ensure(true, true, "")

		// Assert
		require.EqualError(t, err, "build the egress proxy image (a run without injected credentials can skip it with --no-proxy): proxy build failed")
		assert.Empty(t, built())
	})

}

func TestBuildProxy(t *testing.T) {
	t.Run("builds the proxy image for this CLI version, then prunes", func(t *testing.T) {
		// Arrange
		var image, version string
		var opts sidecars.BuildOptions
		pruned := false
		svc := New(&dockertest.Fake{
			BuildProxyImageFn: func(i, v, _ string, o sidecars.BuildOptions) error {
				image, version, opts = i, v, o
				return nil
			},
			PruneImagesFn: func() (string, error) { pruned = true; return "", nil },
		})

		// Act
		err := svc.BuildProxy(sidecars.BuildOptions{NoCache: true})

		// Assert
		require.NoError(t, err)
		assert.Equal(t, sidecars.ProxyImage, image)
		assert.Equal(t, buildinfo.Version, version)
		assert.True(t, opts.NoCache)
		assert.True(t, pruned)
	})

	t.Run("build error is returned without pruning", func(t *testing.T) {
		// Arrange
		pruned := false
		svc := New(&dockertest.Fake{
			BuildProxyImageFn: func(string, string, string, sidecars.BuildOptions) error { return fmt.Errorf("build failed") },
			PruneImagesFn:     func() (string, error) { pruned = true; return "", nil },
		})

		// Act
		err := svc.BuildProxy(sidecars.BuildOptions{})

		// Assert
		require.ErrorContains(t, err, "build failed")
		assert.False(t, pruned)
	})
}

func Test_ensureProxy(t *testing.T) {
	t.Run("builds a missing image without pruning during agentic run", func(t *testing.T) {
		// Arrange
		iostreamstest.StubErr(t)
		var built string
		var registry string
		pruned := false
		svc := New(&dockertest.Fake{
			BuildProxyImageFn: func(image, _, _ string, opts sidecars.BuildOptions) error {
				built = image
				registry = opts.Registry
				return nil
			},
			PruneImagesFn: func() (string, error) { pruned = true; return "", nil },
		})

		// Act
		err := svc.ensureProxy("registry.example.test")

		// Assert
		require.NoError(t, err)
		assert.Equal(t, sidecars.ProxyImage, built)
		assert.Equal(t, "registry.example.test", registry)
		assert.False(t, pruned)
	})

	t.Run("skips build when image already exists at current version", func(t *testing.T) {
		// Arrange
		built := false
		svc := New(&dockertest.Fake{
			InspectImageFn: dockertest.InspectReturns(&docker.ImageInfo{
				Image:      sidecars.ProxyImage,
				CLIVersion: buildinfo.Version,
			}, nil),
			BuildProxyImageFn: func(string, string, string, sidecars.BuildOptions) error {
				built = true
				return nil
			},
		})

		// Act
		err := svc.ensureProxy("")

		// Assert
		require.NoError(t, err)
		assert.False(t, built)
	})

	t.Run("failed refresh of an existing image only warns", func(t *testing.T) {
		// Arrange
		logBuf := iostreamstest.StubErr(t)
		svc := New(&dockertest.Fake{
			InspectImageFn:    dockertest.InspectReturns(&docker.ImageInfo{CLIVersion: "0.1.0"}, nil),
			BuildProxyImageFn: func(string, string, string, sidecars.BuildOptions) error { return fmt.Errorf("offline") },
		})

		// Act
		err := svc.ensureProxy("")

		// Assert
		require.NoError(t, err)
		assert.Contains(t, logBuf.String(), "could not refresh agentic-proxy, using the image of agentic 0.1.0")
	})
}

func Test_ensureDind(t *testing.T) {
	fresh := formatTestLabelTime(time.Now())

	for _, tc := range []struct {
		name    string
		info    *docker.ImageInfo
		want    []string
		wantLog string
	}{
		{
			name: "current image is reused",
			info: &docker.ImageInfo{CLIVersion: buildinfo.Version, Built: fresh},
		},
		{
			name:    "missing image is built",
			want:    []string{sidecars.DindImage},
			wantLog: "building agentic-dind (image missing)",
		},
		{
			name: "stale image is rebuilt to pick up base patches",
			info: &docker.ImageInfo{
				CLIVersion: buildinfo.Version,
				Built:      formatTestLabelTime(time.Now().Add(-sidecars.DindImageMaxAge - time.Hour)),
			},
			want:    []string{sidecars.DindImage},
			wantLog: "building agentic-dind (older than",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			logBuf := iostreamstest.StubErr(t)
			fake, built := recordBuilds()
			fake.InspectImageFn = dockertest.InspectReturns(tc.info, nil)

			// Act
			err := New(fake).ensureDind("")

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tc.want, built())
			assert.Contains(t, logBuf.String(), tc.wantLog)
		})
	}

	t.Run("failed refresh of an existing image only warns", func(t *testing.T) {
		// Arrange
		logBuf := iostreamstest.StubErr(t)
		svc := New(&dockertest.Fake{
			InspectImageFn:   dockertest.InspectReturns(&docker.ImageInfo{CLIVersion: "older", Built: fresh}, nil),
			BuildDindImageFn: func(string, sidecars.BuildOptions) error { return fmt.Errorf("offline") },
		})

		// Act
		err := svc.ensureDind("")

		// Assert
		require.NoError(t, err)
		assert.Contains(t, logBuf.String(), "could not refresh agentic-dind")
	})

	t.Run("failed build of a missing image errors", func(t *testing.T) {
		// Arrange
		iostreamstest.StubErr(t)
		svc := New(&dockertest.Fake{
			BuildDindImageFn: func(string, sidecars.BuildOptions) error { return fmt.Errorf("offline") },
		})

		// Act
		err := svc.ensureDind("")

		// Assert
		assert.ErrorContains(t, err, "offline")
	})
}
