package clean

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dylanvgils/agentic-cli/internal/config/agentichome"
	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/image/sidecars"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams/iostreamstest"
	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker/dockertest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// errFake is a docker failure the tests expect to see returned.
var errFake = errors.New("docker error")

func TestService_Resolve(t *testing.T) {
	t.Run("all scope with a tool narrows to that tool and keeps the shared resources", func(t *testing.T) {
		// Arrange
		var capturedFilters []docker.ImageFilter
		d := &dockertest.Fake{
			ListAllImagesFn: func(filters ...docker.ImageFilter) ([]*docker.ImageInfo, error) {
				capturedFilters = filters
				return []*docker.ImageInfo{
					{Image: "agentic-claude", Namespace: "agentic", Tool: "claude"},
				}, nil
			},
		}

		// Act
		plan, err := New(t.TempDir(), d, builtinRegistry(), fakeRuns{}).Resolve(Scope{All: true, Tool: "claude"})

		// Assert
		require.NoError(t, err)
		require.Len(t, plan.Targets, 1)
		assert.Equal(t, []docker.ImageFilter{docker.ToolFilter("claude")}, capturedFilters)
		assert.False(t, plan.SharedResources)
	})

	t.Run("bare all scope also removes the shared resources", func(t *testing.T) {
		// Act
		plan, err := New(t.TempDir(), &dockertest.Fake{}, builtinRegistry(), fakeRuns{}).Resolve(Scope{All: true})

		// Assert
		require.NoError(t, err)
		assert.True(t, plan.SharedResources)
	})

	t.Run("whole namespace scope targets its tool images only", func(t *testing.T) {
		// Arrange
		var capturedFilters []docker.ImageFilter
		d := &dockertest.Fake{
			ListAllImagesFn: func(filters ...docker.ImageFilter) ([]*docker.ImageInfo, error) {
				capturedFilters = filters
				return []*docker.ImageInfo{{Image: "work-claude", Namespace: "work", Tool: "claude"}}, nil
			},
		}
		svc := New(t.TempDir(), d, builtinRegistry(), fakeRuns{})

		// Act
		plan, err := svc.Resolve(Scope{Namespace: "work", WholeNamespace: true})

		// Assert
		require.NoError(t, err)
		assert.Equal(t, Plan{Targets: []Target{{Label: "work/claude", Tool: "claude", Image: "work-claude"}}}, plan)
		assert.Equal(t, []docker.ImageFilter{docker.NamespaceFilter("work")}, capturedFilters)
	})

	t.Run("single tool resolves to its image in the namespace", func(t *testing.T) {
		// Act
		plan, err := New(t.TempDir(), &dockertest.Fake{}, builtinRegistry(), fakeRuns{}).Resolve(Scope{Tool: "claude", Namespace: "agentic"})

		// Assert
		require.NoError(t, err)
		assert.Equal(t, Plan{Targets: []Target{{Label: "agentic-claude", Tool: "claude", Image: "agentic-claude"}}}, plan)
	})

	t.Run("unknown tool resolves to its image in the namespace", func(t *testing.T) {
		// Arrange
		var filters []docker.ImageFilter
		d := &dockertest.Fake{ListAllImagesFn: func(f ...docker.ImageFilter) ([]*docker.ImageInfo, error) {
			filters = f
			return []*docker.ImageInfo{{Image: "work-removed", Namespace: "work", Tool: "removed"}}, nil
		}}
		svc := New(t.TempDir(), d, builtinRegistry(), fakeRuns{})

		// Act
		plan, err := svc.Resolve(Scope{Tool: "removed", Namespace: "work"})

		// Assert
		require.NoError(t, err)
		assert.Equal(t, Plan{Targets: []Target{{Label: "work-removed", Tool: "removed", Image: "work-removed"}}}, plan)
		assert.Equal(t, []docker.ImageFilter{docker.ToolFilter("removed"), docker.NamespaceFilter("work")}, filters)
	})

	t.Run("unknown tool without an image returns error", func(t *testing.T) {
		// Act
		_, err := New(t.TempDir(), &dockertest.Fake{}, builtinRegistry(), fakeRuns{}).Resolve(Scope{Tool: "nonexistent", Namespace: "agentic"})

		// Assert
		require.Error(t, err)
		assert.Contains(t, err.Error(), "unknown tool")
	})
}

func Test_listTargets(t *testing.T) {
	t.Run("includes unknown tools, but no sidecar, base or dockerd images", func(t *testing.T) {
		// Arrange
		d := &dockertest.Fake{
			ListAllImagesFn: func(...docker.ImageFilter) ([]*docker.ImageInfo, error) {
				return []*docker.ImageInfo{
					{Image: "agentic-proxy", Tool: "proxy"},
					{Image: "agentic-base", Namespace: "agentic"},
					{
						Image:         "work-claude-dockerd",
						Namespace:     "work",
						Tool:          "dockerd",
						DockerdParent: "sha256:test",
					},
					{Image: "work-claude", Namespace: "work", Tool: "claude"},
					{Image: "work-removed", Namespace: "work", Tool: "removed"},
				}, nil
			},
		}

		// Act
		targets, err := New(t.TempDir(), d, builtinRegistry(), fakeRuns{}).listTargets()

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []Target{
			{Label: "work/claude", Tool: "claude", Image: "work-claude"},
			{Label: "work/removed", Tool: "removed", Image: "work-removed"},
		}, targets)
	})

	t.Run("includes a dockerd image whose tool image is gone", func(t *testing.T) {
		// Arrange
		dockerd := &docker.ImageInfo{
			Image:         "work-claude-dockerd",
			Namespace:     "work",
			Tool:          "dockerd",
			DockerdParent: "sha256:test",
		}
		d := &dockertest.Fake{ListAllImagesFn: func(...docker.ImageFilter) ([]*docker.ImageInfo, error) {
			return []*docker.ImageInfo{dockerd}, nil
		}}
		svc := New(t.TempDir(), d, builtinRegistry(), fakeRuns{})

		// Act
		targets, err := svc.listTargets()

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []Target{{Label: "work/claude", Tool: "claude", Image: "work-claude"}}, targets)
	})

	t.Run("list error propagates", func(t *testing.T) {
		// Arrange
		d := &dockertest.Fake{
			ListAllImagesFn: func(...docker.ImageFilter) ([]*docker.ImageInfo, error) {
				return nil, fmt.Errorf("docker error")
			},
		}

		// Act
		_, err := New(t.TempDir(), d, builtinRegistry(), fakeRuns{}).listTargets()

		// Assert
		assert.ErrorContains(t, err, "docker error")
	})
}

func TestService_Apply(t *testing.T) {
	plan := Plan{Targets: []Target{
		{Label: "agentic-claude", Image: "agentic-claude"},
		{Label: "agentic-copilot", Image: "agentic-copilot"},
	}}

	for _, tc := range []struct {
		name   string
		shared bool
	}{
		{name: "keeps the shared resources without SharedResources", shared: false},
		{name: "removes the shared resources with SharedResources", shared: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			networkRemoved := false
			d := &dockertest.Fake{RemoveNetworkFn: func() error {
				networkRemoved = true
				return nil
			}}
			withShared := plan
			withShared.SharedResources = tc.shared

			// Act
			var err error
			iostreamstest.CaptureErr(t, func() { err = New(t.TempDir(), d, builtinRegistry(), fakeRuns{}).Apply(withShared) })

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tc.shared, networkRemoved)
		})
	}

	t.Run("cleans each target after its dockerd image", func(t *testing.T) {
		// Arrange
		var cleaned []string
		d := &dockertest.Fake{CleanImageFn: recordCleans(&cleaned, "")}

		// Act
		var err error
		out := iostreamstest.CaptureErr(t, func() { err = New(t.TempDir(), d, builtinRegistry(), fakeRuns{}).Apply(plan) })

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []string{
			"agentic-claude-dockerd",
			"agentic-claude",
			"agentic-copilot-dockerd",
			"agentic-copilot",
		}, cleaned)
		assert.Equal(t, "=> agentic-claude\n=> agentic-copilot\n", out)
	})

	t.Run("warns and goes on when another runtime fails", func(t *testing.T) {
		// Arrange
		errLog := iostreamstest.StubErr(t)
		var cleaned []string
		d := &dockertest.Fake{CleanImageFn: recordCleans(&cleaned, "")}
		m := &fakeRuntime{
			cleanImage: func(image string) error {
				return fmt.Errorf("fail on %s", image)
			},
		}

		// Act
		err := New(t.TempDir(), d, builtinRegistry(), fakeRuns{}, m).Apply(plan)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []string{
			"agentic-claude-dockerd",
			"agentic-claude",
			"agentic-copilot-dockerd",
			"agentic-copilot",
		}, cleaned)
		assert.Contains(t, errLog.String(), "kept agentic-claude: fail on agentic-claude")
	})

	t.Run("removes stored custom installs no image uses anymore", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		helm := []agenticrc.CustomInstall{{Name: "helm", Run: []string{"echo helm"}}}
		lint := []agenticrc.CustomInstall{{Name: "golangci-lint", Run: []string{"echo lint"}}}
		require.NoError(t, agentichome.SaveCustomInstalls(home, helm))
		require.NoError(t, agentichome.SaveCustomInstalls(home, lint))
		images := map[string]*docker.ImageInfo{
			"agentic-claude":  {Image: "agentic-claude", CustomInstallsHash: agentichome.CustomInstallsHash(helm)},
			"agentic-copilot": {Image: "agentic-copilot", CustomInstallsHash: agentichome.CustomInstallsHash(lint)},
			"work-claude":     {Image: "work-claude", CustomInstallsHash: agentichome.CustomInstallsHash(lint)},
		}
		d := &dockertest.Fake{
			ListAllImagesFn: func(...docker.ImageFilter) ([]*docker.ImageInfo, error) {
				var remaining []*docker.ImageInfo
				for _, info := range images {
					remaining = append(remaining, info)
				}
				return remaining, nil
			},
			CleanImageFn: func(image string) error {
				delete(images, image)
				return nil
			},
		}

		// Act
		iostreamstest.CaptureErr(t, func() {
			err := New(home, d, builtinRegistry(), fakeRuns{}).Apply(plan)
			require.NoError(t, err)
		})

		// Assert - lint is still used by work-claude
		_, helmStored := agentichome.LoadCustomInstalls(home, agentichome.CustomInstallsHash(helm))
		_, lintStored := agentichome.LoadCustomInstalls(home, agentichome.CustomInstallsHash(lint))
		assert.False(t, helmStored)
		assert.True(t, lintStored)
	})

	t.Run("removes a cleaned tool's definitions no image records anymore", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		built := customTool("testtool", "https://example.test/built.sh")
		rebuilt := customTool("testtool", "https://example.test/rebuilt.sh")
		kept := customTool("testtool", "https://example.test/kept.sh")
		other := customTool("othertool", "https://example.test/other.sh")
		for _, tool := range []agenticrc.Tool{built, rebuilt, kept, other} {
			require.NoError(t, agentichome.SaveCustomTool(home, tool))
		}
		images := map[string]*docker.ImageInfo{
			"agentic-testtool": {DefinitionHash: agentichome.CustomToolHash(rebuilt)},
			"work-testtool":    {DefinitionHash: agentichome.CustomToolHash(kept)},
		}
		d := &dockertest.Fake{
			ListAllImagesFn: func(...docker.ImageFilter) ([]*docker.ImageInfo, error) {
				return slices.Collect(maps.Values(images)), nil
			},
			CleanImageFn: func(image string) error {
				delete(images, image)
				return nil
			},
		}
		testtoolPlan := Plan{Targets: []Target{{Tool: "testtool", Image: "agentic-testtool"}}}
		svc := New(home, d, builtinRegistry(), fakeRuns{})

		// Act
		var err error
		iostreamstest.CaptureErr(t, func() { err = svc.Apply(testtoolPlan) })

		// Assert
		require.NoError(t, err)
		stored, err := agentichome.LoadCustomTools(home)
		require.NoError(t, err)
		assert.ElementsMatch(t, []agenticrc.Tool{kept, other}, stored)
	})

	t.Run("listing failure leaves stored custom installs alone", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		helm := []agenticrc.CustomInstall{{Name: "helm", Run: []string{"echo helm"}}}
		require.NoError(t, agentichome.SaveCustomInstalls(home, helm))
		d := &dockertest.Fake{
			ListAllImagesFn: func(...docker.ImageFilter) ([]*docker.ImageInfo, error) {
				return nil, fmt.Errorf("docker error")
			},
		}

		// Act
		iostreamstest.CaptureErr(t, func() {
			err := New(home, d, builtinRegistry(), fakeRuns{}).Apply(plan)
			require.NoError(t, err)
		})

		// Assert
		_, stored := agentichome.LoadCustomInstalls(home, agentichome.CustomInstallsHash(helm))
		assert.True(t, stored)
	})

	t.Run("keeps an image an active run uses", func(t *testing.T) {
		// Arrange
		var cleaned []string
		d := &dockertest.Fake{
			CleanImageFn: recordCleans(&cleaned, ""),
		}
		m := &fakeRuntime{cleanImage: recordCleans(&cleaned, "msb ")}
		runs := fakeRuns{images: map[string]bool{"agentic-claude": true}}

		// Act
		iostreamstest.CaptureErr(t, func() {
			err := New(t.TempDir(), d, builtinRegistry(), runs, m).Apply(plan)
			require.NoError(t, err)
		})

		// Assert
		assert.Equal(t, []string{
			"agentic-copilot-dockerd",
			"msb agentic-copilot-dockerd",
			"agentic-copilot",
			"msb agentic-copilot",
		}, cleaned)
	})

	t.Run("removes nothing when the active runs can't be listed", func(t *testing.T) {
		// Arrange
		var cleaned []string
		d := &dockertest.Fake{CleanImageFn: recordCleans(&cleaned, "")}
		svc := New(t.TempDir(), d, builtinRegistry(), failingRuns{err: errFake})

		// Act
		err := svc.Apply(plan)

		// Assert
		require.ErrorIs(t, err, errFake)
		assert.Empty(t, cleaned)
	})

	t.Run("sweeps interrupted runs before the in-use check, warning on failure", func(t *testing.T) {
		// Arrange
		errLog := iostreamstest.StubErr(t)
		var calls []string
		d := &dockertest.Fake{
			SweepRunsFn: func(string) (docker.SweptRuns, error) {
				calls = append(calls, "sweep")
				return docker.SweptRuns{}, errFake
			},
			CleanImageFn: recordCleans(&calls, "clean "),
		}
		runs := fakeRuns{onImages: func() { calls = append(calls, "in use") }}
		claudePlan := Plan{Targets: plan.Targets[:1]}
		svc := New(t.TempDir(), d, builtinRegistry(), runs)

		// Act
		err := svc.Apply(claudePlan)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []string{"sweep", "in use", "clean agentic-claude-dockerd", "clean agentic-claude"}, calls)
		assert.Contains(t, errLog.String(), "could not remove every interrupted run: docker error")
	})

	t.Run("a failed target is named in the error, and everything else is still removed", func(t *testing.T) {
		// Arrange
		logs := iostreamstest.StubErr(t)
		home := t.TempDir()
		writeDataFile(t, home, "copilot")
		writeDataFile(t, home, "pi")
		var cleaned []string
		networkRemoved := false
		d := &dockertest.Fake{
			CleanImageFn: func(image string) error {
				if image == "agentic-copilot-dockerd" {
					return errFake
				}
				cleaned = append(cleaned, image)
				return nil
			},
			RemoveNetworkFn: func() error {
				networkRemoved = true
				return nil
			},
		}
		failing := Plan{
			Targets: []Target{
				{
					Label: "agentic/claude",
					Tool:  "claude",
					Image: "agentic-claude",
				},
				{
					Label: "agentic/copilot",
					Tool:  "copilot",
					Image: "agentic-copilot",
				},
				{
					Label: "agentic/pi",
					Tool:  "pi",
					Image: "agentic-pi",
				},
			},
			SharedResources: true,
			Data: []string{
				"copilot",
				"pi",
			},
		}
		runs := fakeRuns{images: map[string]bool{"agentic-claude": true}}
		svc := New(home, d, builtinRegistry(), runs)

		// Act
		err := svc.Apply(failing)

		// Assert - the kept agentic/claude is no failure
		require.EqualError(t, err, "removal failed for agentic/copilot")
		assert.Contains(t, logs.String(), "agentic: warning: agentic/copilot: docker error\n")
		assert.Equal(t, []string{
			"agentic-pi-dockerd",
			"agentic-pi",
			sidecars.ProxyImage,
			sidecars.DindImage,
			sidecars.AquaImage,
		}, cleaned)
		assert.True(t, networkRemoved)
		assert.Contains(t, logs.String(), "=> copilot (image not removed, kept)\n=> pi\n")
		assert.DirExists(t, filepath.Join(home, tools.ToolsDirName, "copilot"))
		assert.NoDirExists(t, filepath.Join(home, tools.ToolsDirName, "pi"))
	})

	t.Run("a lone failed target returns its own error and keeps its data", func(t *testing.T) {
		// Arrange
		iostreamstest.StubErr(t)
		home := t.TempDir()
		writeDataFile(t, home, "claude")
		d := &dockertest.Fake{CleanImageFn: func(string) error { return errFake }}
		target := Target{
			Label: "agentic-claude",
			Tool:  "claude",
			Image: "agentic-claude",
		}
		lone := Plan{
			Targets: []Target{target},
			Data:    []string{"claude"},
		}
		svc := New(home, d, builtinRegistry(), fakeRuns{})

		// Act
		err := svc.Apply(lone)

		// Assert
		assert.Equal(t, errFake, err)
		assert.DirExists(t, filepath.Join(home, tools.ToolsDirName, "claude"))
	})
}

func Test_Service_removeSharedResources(t *testing.T) {
	t.Run("cleans base, proxy image, sweeps, and removes network", func(t *testing.T) {
		// Arrange
		logBuf := iostreamstest.StubErr(t)
		var cleaned []string
		basesCleaned := false
		var swept []string
		var sweptHome string
		networkRemoved := false
		d := &dockertest.Fake{
			CleanImageFn: func(image string) error {
				cleaned = append(cleaned, image)
				return nil
			},
			CleanBaseImagesFn: func() error {
				basesCleaned = true
				return nil
			},
			SweepRunsFn: func(toolHome string) (docker.SweptRuns, error) {
				sweptHome = toolHome
				swept = append(swept, "runs")
				return docker.SweptRuns{}, nil
			},
			RemoveNetworkFn: func() error {
				networkRemoved = true
				return nil
			},
		}
		runs := fakeRuns{onImages: func() { swept = append(swept, "in use") }}
		failures := logging.NewFailures(removalAction, 5)
		svc := New("/agentic-home", d, builtinRegistry(), runs)

		// Act
		svc.removeSharedResources(failures)

		// Assert
		require.NoError(t, failures.Err())
		out := logBuf.String()
		assert.True(t, basesCleaned)
		assert.Contains(t, cleaned, sidecars.ProxyImage)
		assert.Contains(t, cleaned, sidecars.DindImage)
		assert.Equal(t, []string{"runs", "in use"}, swept, "interrupted runs must go before the in-use check")
		assert.Equal(t, "/agentic-home", sweptHome)
		assert.True(t, networkRemoved)
		assert.Contains(t, out, "=> base")
		assert.Contains(t, out, "=> "+sidecars.ProxyImage)
		assert.Contains(t, out, "=> network")
		assert.Contains(t, out, "agentic: removing shared resources")
	})

	for _, tc := range []struct {
		failed string
		d      *dockertest.Fake
		runs   ActiveRuns
	}{
		{
			failed: "base",
			d:      &dockertest.Fake{CleanBaseImagesFn: func() error { return errFake }},
			runs:   fakeRuns{},
		},
		{
			failed: "interrupted runs",
			d: &dockertest.Fake{SweepRunsFn: func(string) (docker.SweptRuns, error) {
				return docker.SweptRuns{}, errFake
			}},
			runs: fakeRuns{},
		},
		{
			failed: "sidecar images",
			d:      &dockertest.Fake{},
			runs:   failingRuns{err: errFake},
		},
		{
			failed: sidecars.DindImage,
			d: &dockertest.Fake{CleanImageFn: func(image string) error {
				if image == sidecars.DindImage {
					return errFake
				}
				return nil
			}},
			runs: fakeRuns{},
		},
	} {
		t.Run("goes on after a failure of "+tc.failed, func(t *testing.T) {
			// Arrange
			iostreamstest.StubErr(t)
			networkRemoved := false
			tc.d.RemoveNetworkFn = func() error {
				networkRemoved = true
				return nil
			}
			failures := logging.NewFailures(removalAction, 5)
			svc := New("/agentic-home", tc.d, builtinRegistry(), tc.runs)

			// Act
			svc.removeSharedResources(failures)

			// Assert
			require.EqualError(t, failures.Err(), "removal failed for "+tc.failed)
			assert.True(t, networkRemoved)
		})
	}
}

func Test_Plan_size(t *testing.T) {
	for _, tc := range []struct {
		name string
		plan Plan
		want int
	}{
		{name: "one image", plan: Plan{Targets: []Target{{Image: "agentic-claude"}}}, want: 1},
		{name: "one data dir", plan: Plan{Data: []string{"claude"}}, want: 1},
		{
			name: "an image and its tool's data",
			plan: Plan{
				Targets: []Target{{Tool: "claude"}},
				Data:    []string{"claude"},
			},
			want: 1,
		},
		{name: "the shared resources", plan: Plan{SharedResources: true}, want: 5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			size := tc.plan.size()

			// Assert
			assert.Equal(t, tc.want, size)
		})
	}
}

func TestService_Prune(t *testing.T) {
	t.Run("sweeps runs, then prunes images and the confirmed cache", func(t *testing.T) {
		// Arrange
		var ran []string
		var sweptHome string
		d := &dockertest.Fake{
			SweepRunsFn: func(toolHome string) (docker.SweptRuns, error) {
				sweptHome = toolHome
				ran = append(ran, "runs")
				return docker.SweptRuns{
					Sidecars: []string{"agentic-proxy-abc"},
					Networks: []string{"agentic-run-abc"},
				}, nil
			},
			PruneImagesFn: func() (string, error) {
				ran = append(ran, "images")
				return "", nil
			},
			PruneBuildCacheFn: func() (string, error) {
				ran = append(ran, "cache")
				return "", nil
			},
		}

		// Act
		out := iostreamstest.CaptureErr(t, func() {
			err := New("/agentic-home", d, builtinRegistry(), fakeRuns{}).Prune(false, func() bool { return true })
			require.NoError(t, err)
		})

		// Assert
		assert.Equal(t, []string{"runs", "images", "cache"}, ran)
		assert.Equal(t, "/agentic-home", sweptHome)
		assert.Contains(t, out, "=> leftover sidecars\n   agentic-proxy-abc\n=> leftover run networks\n   agentic-run-abc\n")
		assert.Contains(t, out, "=> build cache\n")
	})

	t.Run("keeps the build cache when not confirmed", func(t *testing.T) {
		// Arrange
		cachePruned := false
		d := &dockertest.Fake{PruneBuildCacheFn: func() (string, error) {
			cachePruned = true
			return "", nil
		}}

		// Act
		out := iostreamstest.CaptureErr(t, func() {
			err := New("/agentic-home", d, builtinRegistry(), fakeRuns{}).Prune(false, func() bool { return false })
			require.NoError(t, err)
		})

		// Assert
		assert.False(t, cachePruned)
		assert.Contains(t, out, "=> build cache (kept)")
	})

	t.Run("with logs removes every run's logs, regardless of age", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		logDir := logging.Dir(home, "0123456789ab", time.Now())
		require.NoError(t, os.MkdirAll(logDir, 0o750))

		// Act
		out := iostreamstest.CaptureErr(t, func() {
			err := New(home, &dockertest.Fake{}, builtinRegistry(), fakeRuns{}).Prune(true, func() bool { return false })
			require.NoError(t, err)
		})

		// Assert
		assert.NoDirExists(t, logDir)
		assert.Contains(t, out, "=> run logs\n")
	})

	t.Run("a failed sweep stops before pruning", func(t *testing.T) {
		// Arrange
		imagesPruned := false
		d := &dockertest.Fake{
			SweepRunsFn: func(string) (docker.SweptRuns, error) { return docker.SweptRuns{}, fmt.Errorf("sweep failed") },
			PruneImagesFn: func() (string, error) {
				imagesPruned = true
				return "", nil
			},
		}

		// Act
		var err error
		iostreamstest.CaptureErr(t, func() {
			err = New("/agentic-home", d, builtinRegistry(), fakeRuns{}).Prune(false, func() bool { return true })
		})

		// Assert
		require.ErrorContains(t, err, "sweep failed")
		assert.False(t, imagesPruned)
	})

	t.Run("removes definitions no image records and lists their tools", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		unused := customTool("testtool", "https://example.test/old.sh")
		used := customTool("testtool", "https://example.test/new.sh")
		for _, tool := range []agenticrc.Tool{unused, used} {
			require.NoError(t, agentichome.SaveCustomTool(home, tool))
		}
		image := &docker.ImageInfo{DefinitionHash: agentichome.CustomToolHash(used)}
		d := &dockertest.Fake{
			ListAllImagesFn: func(...docker.ImageFilter) ([]*docker.ImageInfo, error) {
				return []*docker.ImageInfo{image}, nil
			},
		}

		// Act
		out := iostreamstest.CaptureErr(t, func() {
			err := New(home, d, builtinRegistry(), fakeRuns{}).Prune(false, func() bool { return false })
			require.NoError(t, err)
		})

		// Assert
		stored, err := agentichome.LoadCustomTools(home)
		require.NoError(t, err)
		assert.Equal(t, []agenticrc.Tool{used}, stored)
		assert.Contains(t, out, "=> unused tool definitions\n   testtool\n")
	})

	t.Run("removes custom installs no image records and lists their names", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		unused := []agenticrc.CustomInstall{
			{Name: "helm", Run: []string{"echo old"}},
			{Name: "golangci-lint", Run: []string{"echo lint"}},
		}
		used := []agenticrc.CustomInstall{{Name: "helm", Run: []string{"echo new"}}}
		for _, installs := range [][]agenticrc.CustomInstall{unused, used} {
			require.NoError(t, agentichome.SaveCustomInstalls(home, installs))
		}
		brokenHash := strings.Repeat("0", 64)
		brokenPath := filepath.Join(home, agentichome.CustomInstallsDirName, brokenHash+".json")
		require.NoError(t, os.WriteFile(brokenPath, []byte("{"), 0o600))
		usedHash := agentichome.CustomInstallsHash(used)
		image := &docker.ImageInfo{CustomInstallsHash: usedHash}
		d := &dockertest.Fake{
			ListAllImagesFn: func(...docker.ImageFilter) ([]*docker.ImageInfo, error) {
				return []*docker.ImageInfo{image}, nil
			},
		}

		// Act
		out := iostreamstest.CaptureErr(t, func() {
			err := New(home, d, builtinRegistry(), fakeRuns{}).Prune(false, func() bool { return false })
			require.NoError(t, err)
		})

		// Assert
		stored, err := agentichome.StoredCustomInstalls(home)
		require.NoError(t, err)
		assert.Equal(t, []string{usedHash}, stored)
		assert.Contains(t, out, "=> unused custom installs\n   "+brokenHash+"\n   helm, golangci-lint\n")
	})

	t.Run("a failed image listing deletes nothing stored", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		installs := []agenticrc.CustomInstall{{Name: "helm", Run: []string{"echo helm"}}}
		require.NoError(t, agentichome.SaveCustomInstalls(home, installs))
		tool := customTool("testtool", "https://example.test/old.sh")
		require.NoError(t, agentichome.SaveCustomTool(home, tool))
		d := &dockertest.Fake{
			ListAllImagesFn: func(...docker.ImageFilter) ([]*docker.ImageInfo, error) {
				return nil, fmt.Errorf("list failed")
			},
		}

		// Act
		var err error
		iostreamstest.CaptureErr(t, func() {
			err = New(home, d, builtinRegistry(), fakeRuns{}).Prune(false, func() bool { return false })
		})

		// Assert
		require.ErrorContains(t, err, "list failed")
		stored, loadErr := agentichome.LoadCustomTools(home)
		require.NoError(t, loadErr)
		assert.Equal(t, []agenticrc.Tool{tool}, stored)
		_, installsStored := agentichome.LoadCustomInstalls(home, agentichome.CustomInstallsHash(installs))
		assert.True(t, installsStored)
	})
}

func TestService_CleanProxy(t *testing.T) {
	// Arrange
	errLog := iostreamstest.StubErr(t)
	var calls []string
	d := &dockertest.Fake{
		SweepRunsFn: func(string) (docker.SweptRuns, error) {
			calls = append(calls, "sweep")
			return docker.SweptRuns{}, errFake
		},
		CleanImageFn: recordCleans(&calls, "clean "),
	}
	runs := fakeRuns{onImages: func() { calls = append(calls, "in use") }}
	svc := New("/agentic-home", d, builtinRegistry(), runs)

	// Act
	err := svc.CleanProxy()

	// Assert - a leftover proxy goes before the in-use check, and a failed sweep only warns
	require.NoError(t, err)
	assert.Equal(t, []string{"sweep", "in use", "clean " + sidecars.ProxyImage}, calls)
	assert.Contains(t, errLog.String(), "could not remove every interrupted run: docker error")
}

func Test_cleanSidecarImages(t *testing.T) {
	t.Run("keeps a sidecar image an active run uses", func(t *testing.T) {
		// Arrange
		var cleaned []string
		d := &dockertest.Fake{CleanImageFn: recordCleans(&cleaned, "")}
		runs := fakeRuns{images: map[string]bool{sidecars.ProxyImage: true}}
		svc := New("/agentic-home", d, builtinRegistry(), runs)

		iostreamstest.StubErr(t)
		failures := logging.NewFailures(removalAction, 2)

		// Act
		svc.cleanSidecarImages(failures, sidecars.ProxyImage, sidecars.DindImage)

		// Assert
		require.NoError(t, failures.Err())
		assert.Equal(t, []string{sidecars.DindImage}, cleaned)
	})

	t.Run("active runs list error propagates", func(t *testing.T) {
		// Arrange
		svc := New("/agentic-home", &dockertest.Fake{}, builtinRegistry(), failingRuns{err: errFake})
		failures := logging.NewFailures(removalAction, 1)

		// Act
		svc.cleanSidecarImages(failures, sidecars.ProxyImage)

		// Assert
		assert.ErrorIs(t, failures.Err(), errFake)
	})
}

func Test_stepKept(t *testing.T) {
	for _, tc := range []struct {
		name  string
		inUse bool
		want  string
	}{
		{name: "image in use is marked as kept", inUse: true, want: "=> agentic-claude (in use, kept)\n"},
		{name: "unused image is a plain step", want: "=> agentic-claude\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			var kept bool
			out := iostreamstest.CaptureErr(t, func() { kept = stepKept("agentic-claude", tc.inUse) })

			// Assert
			assert.Equal(t, tc.inUse, kept)
			assert.Equal(t, tc.want, out)
		})
	}
}

func Test_stepRemoved(t *testing.T) {
	for _, tc := range []struct {
		name    string
		removed []string
		want    string
	}{
		{
			name:    "lists the removed names under the label",
			removed: []string{"agentic-docker-abc", "agentic-proxy-abc"},
			want:    "=> leftover sidecars\n   agentic-docker-abc\n   agentic-proxy-abc\n",
		},
		{
			name: "reports none when nothing was removed",
			want: "=> leftover sidecars\n   none\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			out := iostreamstest.CaptureErr(t, func() { stepRemoved("leftover sidecars", tc.removed) })

			// Assert
			assert.Equal(t, tc.want, out)
		})
	}
}

func Test_stepReclaimed(t *testing.T) {
	for _, tc := range []struct {
		name string
		size string
		err  error
		want string
	}{
		{name: "reports the reclaimed space under the label", size: "1.5GB", want: "=> build cache\n   reclaimed 1.5GB\n"},
		{name: "an unknown size prints only the label", want: "=> build cache\n"},
		{name: "returns the error", err: errFake, want: "=> build cache\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			var err error
			out := iostreamstest.CaptureErr(t, func() {
				err = stepReclaimed("build cache", func() (string, error) { return tc.size, tc.err })
			})

			// Assert
			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.want, out)
		})
	}
}
