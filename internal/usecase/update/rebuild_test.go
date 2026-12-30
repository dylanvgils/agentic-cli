package update

import (
	"errors"
	"os"
	"testing"
	"time"

	"github.com/dylanvgils/agentic-cli/internal/config/agentichome"
	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/image/layers"
	"github.com/dylanvgils/agentic-cli/internal/image/toolimage"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/image/versions"
	"github.com/dylanvgils/agentic-cli/internal/infra/buildinfo"
	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams/iostreamstest"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker/dockertest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_Service_updateImage(t *testing.T) {
	baseLayers := layers.BuildLayers(nil)
	currentVersions := docker.VersionArgsLabel(layers.Builtin(), baseLayers, nil)
	built := &docker.ImageInfo{
		Version:      "1.0.0",
		VersionArgs:  currentVersions,
		CLIVersion:   buildinfo.Version,
		AptRefreshed: docker.AptRefresh(7 * 24 * time.Hour),
	}
	staleLayers := &docker.ImageInfo{
		Version:      "1.0.0",
		VersionArgs:  layers.BaseName + "@0-old",
		CLIVersion:   buildinfo.Version,
		AptRefreshed: "2026-08-21T00:00:00Z",
	}

	for _, tc := range []struct {
		name     string
		info     *docker.ImageInfo
		upstream fakeUpstream
		opts     toolimage.BuildOptions
		want     string
	}{
		{
			name: "nothing but the image for an unbuilt tool",
			want: "=> agentic-claude\n",
		},
		{
			name:     "the version first, then overrides, layers and the apt refresh",
			info:     staleLayers,
			upstream: fakeUpstream{latest: "1.0.0"},
			opts:     toolimage.BuildOptions{AptPackages: []string{"curl"}},
			want: "=> agentic-claude\n   version: 1.0.0 (up to date)\n   apt: curl\n" +
				"   layers:\n     debian: 0-old -> " + versions.Defaults().Debian + "\n" +
				"   apt packages: refresh\n",
		},
	} {
		t.Run("reports "+tc.name, func(t *testing.T) {
			// Arrange
			d := &dockertest.Fake{InspectImageFn: dockertest.InspectReturns(tc.info, nil)}
			svc := newTestService(t, d, &tc.upstream)

			// Act
			var err error
			out := iostreamstest.CaptureErr(t, func() { err = svc.updateImage(claudeTarget(tc.opts)) })

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tc.want, out)
		})
	}

	for _, tc := range []struct {
		name          string
		info          *docker.ImageInfo
		inspectErr    error
		upstream      fakeUpstream
		wantKept      bool
		wantUpstreams int
	}{
		{
			name:          "up-to-date image is kept",
			info:          built,
			upstream:      fakeUpstream{latest: "1.0.0"},
			wantKept:      true,
			wantUpstreams: 1,
		},
		{
			name:          "up-to-date tool with other inputs rebuilds",
			info:          staleLayers,
			upstream:      fakeUpstream{latest: "1.0.0"},
			wantUpstreams: 1,
		},
		{
			name:          "newer upstream version rebuilds",
			info:          built,
			upstream:      fakeUpstream{latest: "2.0.0"},
			wantUpstreams: 1,
		},
		{
			name:          "inconclusive upstream check rebuilds",
			info:          built,
			wantUpstreams: 1,
		},
		{
			name:       "inspect error rebuilds without checking upstream",
			info:       built,
			inspectErr: errors.New("docker daemon unreachable"),
			upstream:   fakeUpstream{latest: "1.0.0"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			d := &dockertest.Fake{InspectImageFn: dockertest.InspectReturns(tc.info, tc.inspectErr)}
			builds := stubBuilds(d, nil)
			svc := newTestService(t, d, &tc.upstream)

			// Act
			var err error
			iostreamstest.CaptureErr(t, func() { err = svc.updateImage(claudeTarget(toolimage.BuildOptions{})) })

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tc.wantKept, len(builds.images) == 0)
			assert.Equal(t, tc.wantUpstreams, tc.upstream.calls)
		})
	}

	for _, tc := range []struct {
		name     string
		cli      string
		apt      []string
		wantBust string
	}{
		{
			name:     "a new apt package rebuilds an up-to-date tool with a new cache bust",
			cli:      buildinfo.Version,
			apt:      []string{"make"},
			wantBust: "shared",
		},
		{
			name:     "another CLI version rebuilds an up-to-date tool with its recorded cache bust",
			cli:      "0-old",
			wantBust: "recorded",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			info := *built
			info.CLIVersion = tc.cli
			info.CacheBust = "recorded"
			d := &dockertest.Fake{InspectImageFn: dockertest.InspectReturns(&info, nil)}
			builds := stubBuilds(d, nil)
			target := claudeTarget(toolimage.BuildOptions{
				AptPackages: tc.apt,
				CacheBust:   "shared",
			})
			svc := newTestService(t, d, &fakeUpstream{latest: "1.0.0"})

			// Act
			var err error
			iostreamstest.CaptureErr(t, func() { err = svc.updateImage(target) })

			// Assert
			require.NoError(t, err)
			require.Len(t, builds.opts, 1)
			assert.Equal(t, tc.apt, builds.opts[0].AptPackages)
			assert.Equal(t, tc.wantBust, builds.opts[0].CacheBust)
		})
	}

	for _, tc := range []struct {
		name     string
		skipped  string
		skip     bool
		wantOut  string
		wantBust []string
	}{
		{
			name:     "an image with a skipped install checksum rebuilds with a new cache bust",
			skipped:  "true",
			wantOut:  "   install checksum: was skipped, check again\n",
			wantBust: []string{"shared"},
		},
		{
			name:    "an image with a skipped install checksum is kept when skipping it again",
			skipped: "true",
			skip:    true,
		},
		{
			name: "a verified image is kept when skipping the install checksum",
			skip: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			info := *built
			info.CacheBust = "recorded"
			info.ChecksumSkipped = tc.skipped
			d := &dockertest.Fake{InspectImageFn: dockertest.InspectReturns(&info, nil)}
			builds := stubBuilds(d, nil)
			target := claudeTarget(toolimage.BuildOptions{
				SkipInstallChecksum: tc.skip,
				CacheBust:           "shared",
			})
			svc := newTestService(t, d, &fakeUpstream{latest: "1.0.0"})

			// Act
			var err error
			out := iostreamstest.CaptureErr(t, func() { err = svc.updateImage(target) })

			// Assert
			var busts []string
			for _, opts := range builds.opts {
				busts = append(busts, opts.CacheBust)
			}
			require.NoError(t, err)
			assert.Equal(t, "=> agentic-claude\n   version: 1.0.0 (up to date)\n"+tc.wantOut, out)
			assert.Equal(t, tc.wantBust, busts)
		})
	}

	t.Run("an up-to-date image whose custom installs aren't found keeps them", func(t *testing.T) {
		// Arrange
		info := *built
		info.CustomInstalls = "helm"
		info.CustomInstallsHash = "abc123"
		d := &dockertest.Fake{InspectImageFn: dockertest.InspectReturns(&info, nil)}
		builds := stubBuilds(d, nil)
		svc := newTestService(t, d, &fakeUpstream{latest: "1.0.0"})

		// Act
		var err error
		iostreamstest.CaptureErr(t, func() { err = svc.updateImage(claudeTarget(toolimage.BuildOptions{})) })

		// Assert
		require.NoError(t, err)
		assert.Empty(t, builds.opts)
	})

	t.Run("a new version of the tool's own base rebuilds", func(t *testing.T) {
		// Arrange
		current := docker.VersionArgsLabel(layers.Builtin(), []string{layers.BaseName}, nil)
		info := *built
		info.VersionArgs = current + ",node@0-old"
		d := &dockertest.Fake{InspectImageFn: dockertest.InspectReturns(&info, nil)}
		builds := stubBuilds(d, nil)
		target := claudeTarget(toolimage.BuildOptions{})
		target.Tool.Build.Extras = []string{"node"}
		svc := newTestService(t, d, &fakeUpstream{latest: "1.0.0"})

		// Act
		var err error
		out := iostreamstest.CaptureErr(t, func() { err = svc.updateImage(target) })

		// Assert
		require.NoError(t, err)
		assert.Contains(t, out, "node: 0-old -> ")
		assert.Len(t, builds.images, 1)
	})

	t.Run("build error propagates", func(t *testing.T) {
		// Arrange
		d := &dockertest.Fake{InspectImageFn: dockertest.InspectReturns(built, nil)}
		stubBuilds(d, errors.New("docker daemon not running"))
		svc := newTestService(t, d, &fakeUpstream{})

		// Act
		var err error
		iostreamstest.CaptureErr(t, func() { err = svc.updateImage(claudeTarget(toolimage.BuildOptions{})) })

		// Assert
		assert.ErrorContains(t, err, "docker daemon not running")
	})

	for _, tc := range []struct {
		name       string
		noCache    bool
		pullErr    error
		wantPulls  int
		wantBuilds int
		wantErr    string
	}{
		{
			name:       "an up-to-date image on an old base is rebuilt",
			wantPulls:  1,
			wantBuilds: 1,
		},
		{
			name:      "a failed base check never rebuilds",
			pullErr:   errors.New("registry unreachable"),
			wantPulls: 1,
			wantErr:   "registry unreachable",
		},
		{
			name:       "no-cache rebuilds an up-to-date image without checking its base",
			noCache:    true,
			wantBuilds: 1,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			iostreamstest.StubErr(t)
			pulls := 0
			d := &dockertest.Fake{
				InspectImageFn: dockertest.InspectReturns(built, nil),
				PullBaseFn: func(string, string) (bool, error) {
					pulls++
					return false, tc.pullErr
				},
			}
			builds := stubBuilds(d, nil)
			svc := newTestService(t, d, &fakeUpstream{latest: "1.0.0"})
			target := claudeTarget(toolimage.BuildOptions{
				NoCache: tc.noCache,
				Pull:    true,
			})

			// Act
			err := svc.updateImage(target)

			// Assert
			if tc.wantErr != "" {
				require.EqualError(t, err, tc.wantErr)
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, tc.wantPulls, pulls)
			assert.Len(t, builds.images, tc.wantBuilds)
		})
	}
}

func Test_Service_toolUpToDate(t *testing.T) {
	built := &docker.ImageInfo{Version: "1.0.0"}

	for _, tc := range []struct {
		name     string
		info     *docker.ImageInfo
		upstream fakeUpstream
		want     bool
		wantLog  string
	}{
		{
			name: "an unbuilt tool isn't up to date",
		},
		{
			name:     "a newer upstream version",
			info:     built,
			upstream: fakeUpstream{latest: "2.0.0"},
			wantLog:  "   version: 1.0.0 -> 2.0.0\n",
		},
		{
			name:     "the upstream version",
			info:     built,
			upstream: fakeUpstream{latest: "1.0.0"},
			want:     true,
			wantLog:  "   version: 1.0.0 (up to date)\n",
		},
		{
			name: "an inconclusive upstream check isn't up to date",
			info: built,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			svc := newTestService(t, &dockertest.Fake{}, &tc.upstream)

			// Act
			var result bool
			out := iostreamstest.CaptureErr(t, func() { result = svc.toolUpToDate(claudeTool(), tc.info) })

			// Assert
			assert.Equal(t, tc.want, result)
			assert.Equal(t, tc.wantLog, out)
		})
	}
}

func Test_Service_baseCurrent(t *testing.T) {
	for _, tc := range []struct {
		name        string
		pull        bool
		current     bool
		pullErr     error
		want        bool
		wantBases   []string
		wantChecked bool
		wantErr     string
		wantOut     string
	}{
		{
			name: "true without a due pull",
			want: true,
		},
		{
			name:        "true on the same base, recording the check",
			pull:        true,
			current:     true,
			want:        true,
			wantBases:   []string{"example.test/debian:12-slim"},
			wantChecked: true,
		},
		{
			name:      "false on a new base",
			pull:      true,
			wantBases: []string{"example.test/debian:12-slim"},
			wantOut:   "   base image: new example.test/debian:12-slim\n",
		},
		{
			name:      "returns a failed pull",
			pull:      true,
			pullErr:   errors.New("registry unreachable"),
			wantBases: []string{"example.test/debian:12-slim"},
			wantErr:   "registry unreachable",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			var bases []string
			d := &dockertest.Fake{
				PullBaseFn: func(_, base string) (bool, error) {
					bases = append(bases, base)
					return tc.current, tc.pullErr
				},
			}
			svc := newTestService(t, d, &fakeUpstream{})
			target := claudeTarget(toolimage.BuildOptions{
				Pull:     tc.pull,
				Registry: "example.test",
				Versions: map[string]string{layers.BaseName: "12-slim"},
			})

			// Act
			var got bool
			var err error
			out := iostreamstest.CaptureErr(t, func() { got, err = svc.baseCurrent(target) })

			// Assert
			if tc.wantErr != "" {
				require.EqualError(t, err, tc.wantErr)
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, tc.want, got)
			assert.Equal(t, tc.wantBases, bases)
			assert.Equal(t, tc.wantOut, out)
			state, err := agentichome.LoadState(svc.home)
			require.NoError(t, err)
			checked := state.LastBaseCheck["agentic-claude"]
			assert.Equal(t, tc.wantChecked, time.Since(checked) < time.Hour)
		})
	}

	t.Run("only warns when the check can't be recorded", func(t *testing.T) {
		// Arrange
		d := &dockertest.Fake{PullBaseFn: func(string, string) (bool, error) { return true, nil }}
		svc := newTestService(t, d, &fakeUpstream{})
		path := agentichome.StateFile(svc.home)
		require.NoError(t, os.WriteFile(path, []byte("{"), 0o600))
		target := claudeTarget(toolimage.BuildOptions{Pull: true})

		// Act
		var got bool
		var err error
		out := iostreamstest.CaptureErr(t, func() { got, err = svc.baseCurrent(target) })

		// Assert
		require.NoError(t, err)
		assert.True(t, got)
		assert.Equal(t, "agentic: warning: could not record the base image check of agentic-claude: "+
			"parse "+path+": unexpected end of JSON input\n", out)
	})
}

func Test_Service_rebuild(t *testing.T) {
	t.Run("stores custom installs again when a prune removed them during the build", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		installs := []agenticrc.CustomInstall{{Name: "helm", Run: []string{"echo helm"}}}
		hash := agentichome.CustomInstallsHash(installs)
		d := &dockertest.Fake{BuildToolFn: func(tools.Tool, string, toolimage.BuildOptions) error {
			return agentichome.RemoveCustomInstalls(home, hash)
		}}
		svc := New(d, &fakeUpstream{}, builtinRegistry(), layers.Builtin(), home)
		opts := toolimage.BuildOptions{CustomInstalls: installs}

		// Act
		err := svc.rebuild(claudeTarget(opts), nil)

		// Assert
		require.NoError(t, err)
		_, ok := agentichome.LoadCustomInstalls(home, hash)
		assert.True(t, ok)
	})

	t.Run("stores custom installs before building", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		installs := []agenticrc.CustomInstall{{Name: "helm", Run: []string{"echo helm"}}}
		svc := New(&dockertest.Fake{}, &fakeUpstream{}, builtinRegistry(), layers.Builtin(), home)
		opts := toolimage.BuildOptions{CustomInstalls: installs}

		// Act
		err := svc.rebuild(claudeTarget(opts), nil)

		// Assert
		require.NoError(t, err)
		stored, ok := agentichome.LoadCustomInstalls(home, agentichome.CustomInstallsHash(installs))
		assert.True(t, ok)
		assert.Equal(t, installs, stored)
	})

	t.Run("recovers base, apt packages and pull time from the labels", func(t *testing.T) {
		// Arrange
		d := &dockertest.Fake{}
		built := stubBuilds(d, nil)
		info := &docker.ImageInfo{
			Base:           "node@24.0.0,java@21.0.1",
			RequestedBases: "java",
			Apt:            "make",
			Pulled:         "2026-08-21T07:18:37Z",
		}
		svc := newTestService(t, d, &fakeUpstream{})

		// Act
		err := svc.rebuild(claudeTarget(toolimage.BuildOptions{}), info)

		// Assert
		require.NoError(t, err)
		require.Len(t, built.opts, 1)
		assert.Equal(t, []string{"java"}, built.opts[0].BaseOverride)
		assert.Equal(t, []string{"make"}, built.opts[0].AptPackages)
		assert.Equal(t, info.Pulled, built.opts[0].Pulled)
	})

	for _, tc := range []struct {
		name       string
		info       *docker.ImageInfo
		userApt    []string
		wantVerify bool
	}{
		{name: "skips apt verification without user packages", info: &docker.ImageInfo{Apt: "make"}},
		{
			name:    "skips apt verification when the image has every user package",
			info:    &docker.ImageInfo{Apt: "make,gcc"},
			userApt: []string{"make"},
		},
		{
			name:       "verifies apt when a user package is new to the image",
			info:       &docker.ImageInfo{Apt: "make"},
			userApt:    []string{"gcc"},
			wantVerify: true,
		},
		{name: "verifies apt for a user package on an unbuilt image", userApt: []string{"gcc"}, wantVerify: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			d := &dockertest.Fake{}
			built := stubBuilds(d, nil)
			target := claudeTarget(toolimage.BuildOptions{AptPackages: tc.userApt})
			svc := newTestService(t, d, &fakeUpstream{})

			// Act
			err := svc.rebuild(target, tc.info)

			// Assert
			require.NoError(t, err)
			require.Len(t, built.opts, 1)
			assert.Equal(t, tc.wantVerify, built.opts[0].VerifyApt)
		})
	}
}

func Test_rebuildCacheBust(t *testing.T) {
	info := &docker.ImageInfo{CacheBust: "recorded"}

	for _, tc := range []struct {
		name        string
		opts        toolimage.BuildOptions
		sameInstall bool
		want        string
	}{
		{
			name:        "the same install keeps the recorded one",
			opts:        toolimage.BuildOptions{CacheBust: "shared"},
			sameInstall: true,
			want:        "recorded",
		},
		{
			name: "another install takes the shared one",
			opts: toolimage.BuildOptions{CacheBust: "shared"},
			want: "shared",
		},
		{
			name: "no-cache takes the shared one",
			opts: toolimage.BuildOptions{
				NoCache:   true,
				CacheBust: "shared",
			},
			sameInstall: true,
			want:        "shared",
		},
		{
			name: "a skipped install checksum takes the shared one",
			opts: toolimage.BuildOptions{
				SkipInstallChecksum: true,
				CacheBust:           "shared",
			},
			sameInstall: true,
			want:        "shared",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			got := rebuildCacheBust(tc.opts, info, tc.sameInstall)

			// Assert
			assert.Equal(t, tc.want, got)
		})
	}

	t.Run("is new without a recorded or shared one", func(t *testing.T) {
		// Act
		got := rebuildCacheBust(toolimage.BuildOptions{}, nil, false)

		// Assert
		assert.NotEmpty(t, got)
	})
}
