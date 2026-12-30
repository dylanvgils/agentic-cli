package docker

import (
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/dylanvgils/agentic-cli/internal/config/agentichome"
	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/image/layers"
	"github.com/dylanvgils/agentic-cli/internal/image/toolimage"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/image/versions"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewCacheBust(t *testing.T) {
	// Arrange
	first := NewCacheBust()

	// Act
	second := NewCacheBust()

	// Assert
	assert.NotEmpty(t, first)
	assert.NotEqual(t, first, second)
}

func TestBuildBaseLabel(t *testing.T) {
	for _, tc := range []struct {
		name     string
		extras   []string
		versions map[string]string
		want     string
	}{
		{
			name:     "single extra with version",
			extras:   []string{"node"},
			versions: map[string]string{"node": "24.0.0"},
			want:     "node@24.0.0",
		},
		{name: "single extra version missing", extras: []string{"node"}, want: "node"},
		{name: "no extras returns empty string"},
		{
			name:     "multiple extras with versions",
			extras:   []string{"java", "python"},
			versions: map[string]string{"java": "21.0.1", "python": ""},
			want:     "java@21.0.1,python",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			result := buildBaseLabel(tc.extras, tc.versions)

			// Assert
			assert.Equal(t, tc.want, result)
		})
	}
}

func TestVersionArgsLabel(t *testing.T) {
	set := layers.Builtin()

	for _, tc := range []struct {
		name      string
		overrides map[string]string
		want      string
	}{
		{
			name:      "uses overrides when given",
			overrides: map[string]string{"node": "22", "java": "17"},
			want:      "node@22,java@17",
		},
		{
			name: "falls back to embedded defaults",
			want: "node@" + versions.Layer("node") + ",java@" + versions.Layer("java"),
		},
		{
			name:      "mixes overrides and defaults",
			overrides: map[string]string{"java": "17"},
			want:      "node@" + versions.Layer("node") + ",java@17",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			result := VersionArgsLabel(set, []string{"node", "java"}, tc.overrides)

			// Assert
			assert.Equal(t, tc.want, result)
		})
	}
}

func TestRecoverVersionArgs(t *testing.T) {
	for _, tc := range []struct {
		name  string
		label string
		want  map[string]string
	}{
		{
			name:  "parses layer name and version pairs",
			label: "node@24,java@17",
			want:  map[string]string{"node": "24", "java": "17"},
		},
		{name: "skips entries without a version", label: "node@24,java", want: map[string]string{"node": "24"}},
		{name: "empty string returns empty map", want: map[string]string{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			result := RecoverVersionArgs(tc.label)

			// Assert
			assert.Equal(t, tc.want, result)
		})
	}
}

func Test_buildVersionPinsLabel(t *testing.T) {
	for _, tc := range []struct {
		name string
		pins map[string]string
		want string
	}{
		{
			name: "sorts the pins by layer name",
			pins: map[string]string{
				"node": "22",
				"java": "17",
			},
			want: "java@17,node@22",
		},
		{name: "skips layers without a version", pins: map[string]string{"go": ""}},
		{name: "no pins is empty"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			result := buildVersionPinsLabel(tc.pins)

			// Assert
			assert.Equal(t, tc.want, result)
		})
	}
}

func TestRecoverList(t *testing.T) {
	for _, tc := range []struct {
		name  string
		label string
		want  []string
	}{
		{name: "splits comma-separated packages", label: "make,gcc,jq", want: []string{"make", "gcc", "jq"}},
		{name: "trims spaces", label: "make, gcc", want: []string{"make", "gcc"}},
		{name: "empty string returns nil"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			result := RecoverList(tc.label)

			// Assert
			assert.Equal(t, tc.want, result)
		})
	}
}

func Test_recoverExtras(t *testing.T) {
	for _, tc := range []struct {
		name  string
		label string
		want  []string
	}{
		{
			name:  "strips versions from entries",
			label: "node@24.0.0,java@21.0.1,python@3.11",
			want:  []string{"node", "java", "python"},
		},
		{name: "node only", label: "node@24.0.0", want: []string{"node"}},
		{name: "empty string returns nil"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			result := recoverExtras(tc.label)

			// Assert
			assert.Equal(t, tc.want, result)
		})
	}
}

func Test_requestedBases(t *testing.T) {
	for _, tc := range []struct {
		name   string
		labels map[string]string
		want   string
	}{
		{
			name:   "label wins over the image's bases",
			labels: map[string]string{labelBase: "node@24,java@21", labelRequestedBases: "java"},
			want:   "java",
		},
		{
			name:   "empty label means none",
			labels: map[string]string{labelBase: "node@24", labelRequestedBases: ""},
		},
		{
			name:   "image without the label keeps its bases",
			labels: map[string]string{labelBase: "node@24,java@21"},
			want:   "node,java",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			result := requestedBases(tc.labels)

			// Assert
			assert.Equal(t, tc.want, result)
		})
	}
}

func TestRecoveredBaseOverride(t *testing.T) {
	for _, tc := range []struct {
		name string
		info ImageInfo
		opts toolimage.BuildOptions
		want []string
	}{
		{
			name: "recovers the requested bases when override is empty",
			info: ImageInfo{Base: "node@24,java@21,go@1", RequestedBases: "java,go"},
			want: []string{"java", "go"},
		},
		{
			name: "the tool's own bases are not recovered",
			info: ImageInfo{Base: "node@24"},
		},
		{
			name: "explicit override wins over label",
			info: ImageInfo{RequestedBases: "node"},
			opts: toolimage.BuildOptions{BaseOverride: []string{"go"}},
			want: []string{"go"},
		},
		{
			name: "exact mode skips recovery even when empty",
			info: ImageInfo{RequestedBases: "node"},
			opts: toolimage.BuildOptions{BaseOverride: []string{}, BaseExact: true},
			want: []string{},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			result := RecoveredBaseOverride(&tc.info, tc.opts)

			// Assert
			assert.Equal(t, tc.want, result)
		})
	}
}

func TestRecoveredAptPackages(t *testing.T) {
	for _, tc := range []struct {
		name          string
		apt           string
		exact         bool
		wantMerged    []string
		wantRecovered []string
	}{
		{
			name:          "recovers from label and merges with opts",
			apt:           "make,gcc",
			wantMerged:    []string{"make", "gcc", "cmake"},
			wantRecovered: []string{"make", "gcc"},
		},
		{name: "no label to recover from", wantMerged: []string{"cmake"}},
		{name: "exact mode skips recovery", apt: "make", exact: true, wantMerged: []string{"cmake"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			merged, recovered := RecoveredAptPackages(&ImageInfo{
				Apt: tc.apt,
			}, toolimage.BuildOptions{
				AptPackages: []string{"cmake"},
				AptExact:    tc.exact,
			})

			// Assert
			assert.Equal(t, tc.wantMerged, merged)
			assert.Equal(t, tc.wantRecovered, recovered)
		})
	}
}

func TestIsFresh(t *testing.T) {
	for _, tc := range []struct {
		name  string
		label string
		want  bool
	}{
		{name: "timestamp within interval is fresh", label: formatLabelTime(time.Now()), want: true},
		{name: "timestamp older than interval is not fresh", label: formatLabelTime(time.Now().Add(-25 * time.Hour))},
		{name: "empty label is not fresh"},
		{name: "unparseable label is not fresh", label: "not-a-timestamp"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			result := IsFresh(tc.label, 24*time.Hour)

			// Assert
			assert.Equal(t, tc.want, result)
		})
	}
}

func TestSameInputs(t *testing.T) {
	set := layers.Builtin()
	tool := tools.Tool{
		Name:           "testtool",
		DefinitionHash: "test-hash",
	}
	opts := toolimage.BuildOptions{
		BaseOverride: []string{"java"},
		Versions:     map[string]string{"java": "17"},
		AptPackages:  []string{"make"},
		AquaPackages: []string{"example/tool@v1.0.0"},
		AptRefresh:   "2026-08-21T00:00:00Z",
	}

	for _, tc := range []struct {
		name   string
		change func(info *ImageInfo)
		want   bool
	}{
		{
			name:   "the same inputs",
			change: func(*ImageInfo) {},
			want:   true,
		},
		{
			name: "ignores versions and custom installs",
			change: func(info *ImageInfo) {
				info.Version = "1.0.0"
				info.CLIVersion = "0-old"
				info.CustomInstallsHash = "abc123"
			},
			want: true,
		},
		{
			name:   "another definition",
			change: func(info *ImageInfo) { info.DefinitionHash = "other" },
		},
		{
			name:   "other bases",
			change: func(info *ImageInfo) { info.RequestedBases = "" },
		},
		{
			name:   "other layer versions",
			change: func(info *ImageInfo) { info.VersionArgs = "java@0-old" },
		},
		{
			name:   "other pins",
			change: func(info *ImageInfo) { info.VersionPins = "" },
		},
		{
			name:   "other apt packages",
			change: func(info *ImageInfo) { info.Apt = "" },
		},
		{
			name:   "other aqua packages",
			change: func(info *ImageInfo) { info.Aqua = "" },
		},
		{
			name:   "older apt packages",
			change: func(info *ImageInfo) { info.AptRefreshed = "" },
		},
		{
			name:   "a skipped install checksum",
			change: func(info *ImageInfo) { info.ChecksumSkipped = "true" },
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			info := withInputs(ImageInfo{}, tool, set, opts)
			tc.change(&info)

			// Act
			got := SameInputs(&info, tool, set, opts)

			// Assert
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestSameInputs_skippingChecksum(t *testing.T) {
	set := layers.Builtin()
	tool := tools.Tool{Name: "testtool"}
	opts := toolimage.BuildOptions{SkipInstallChecksum: true}

	for _, tc := range []struct {
		name    string
		skipped string
	}{
		{name: "matches an image that skipped it", skipped: "true"},
		{name: "matches a verified image"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			info := withInputs(ImageInfo{}, tool, set, opts)
			info.ChecksumSkipped = tc.skipped

			// Act
			got := SameInputs(&info, tool, set, opts)

			// Assert
			assert.True(t, got)
		})
	}
}

func TestAptRefresh(t *testing.T) {
	// Arrange
	week := 7 * 24 * time.Hour

	// Act
	got := AptRefresh(week)

	// Assert
	start, err := time.Parse(time.RFC3339, got)
	require.NoError(t, err)
	assert.Equal(t, start.Truncate(week), start, "every machine gets the same start")
	assert.True(t, IsFresh(got, week))
}

func TestStampLabels(t *testing.T) {
	client := newTestClient()
	var capturedArgs []string
	stubDockerRunWithStdin(t, client, func(_ io.Reader, args ...string) (string, error) {
		capturedArgs = args
		return "", nil
	})

	for _, tc := range []struct {
		name string
		info ImageInfo
		want []string
	}{
		{
			name: "stamps every label in order",
			info: ImageInfo{
				Namespace:          "agentic",
				Tool:               "claude",
				DefinitionHash:     "test-hash",
				Version:            "1.2.3",
				Base:               "node@24.0.0",
				RequestedBases:     "node",
				VersionArgs:        "node@24",
				VersionPins:        "node@22",
				Apt:                "make,gcc",
				Aqua:               "example/tool@v1.0.0",
				CustomInstalls:     "helm",
				CustomInstallsHash: "abc123",
				Built:              "2026-08-21T00:00:00Z",
				Pulled:             "2026-08-20T00:00:00Z",
				CLIVersion:         "1.0.0",
				CacheBust:          "test-cachebust",
				AptRefreshed:       "2026-08-19T00:00:00Z",
				ChecksumSkipped:    "true",
			},
			want: []string{
				"--label=" + labelNamespace + "=agentic",
				"--label=" + labelTool + "=claude",
				"--label=" + labelToolDefinition + "=test-hash",
				"--label=" + labelToolVersion + "=1.2.3",
				"--label=" + labelBase + "=node@24.0.0",
				"--label=" + labelRequestedBases + "=node",
				"--label=" + labelVersionArgs + "=node@24",
				"--label=" + labelVersionPins + "=node@22",
				"--label=" + labelApt + "=make,gcc",
				"--label=" + labelAqua + "=example/tool@v1.0.0",
				"--label=" + labelCustomInstalls + "=helm",
				"--label=" + labelCustomInstallsHash + "=abc123",
				"--label=" + labelBuilt + "=2026-08-21T00:00:00Z",
				"--label=" + labelPulled + "=2026-08-20T00:00:00Z",
				"--label=" + labelCLIVersion + "=1.0.0",
				"--label=" + labelCacheBust + "=test-cachebust",
				"--label=" + labelAptRefreshed + "=2026-08-19T00:00:00Z",
				"--label=" + labelInstallChecksumSkipped + "=true",
			},
		},
		{
			name: "stamps only the requested bases when empty",
			want: []string{
				"--label=" + labelRequestedBases + "=",
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			want := []string{
				"build",
				"--label=" + sandbox.LabelProject + "=" + sandbox.LabelProjectVal,
			}
			want = append(want, tc.want...)
			want = append(want, "--tag=agentic-claude", "-")

			// Act
			err := client.stampLabels("agentic-claude", tc.info)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, want, capturedArgs)
		})
	}
}

func TestStampImageLabels(t *testing.T) {
	client := newTestClient()

	var capturedArgs []string
	stubDockerRunWithStdin(t, client, func(_ io.Reader, args ...string) (string, error) {
		capturedArgs = args
		return "", nil
	})

	t.Run("maps the build options and detected versions to labels", func(t *testing.T) {
		// Arrange
		stubDockerRunFixed(t, client, "21.0.1\n", nil)
		installs := []agenticrc.CustomInstall{
			{Name: "helm", Run: []string{"echo helm"}},
			{Name: "golangci-lint", Run: []string{"echo lint"}},
		}
		opts := toolimage.BuildOptions{
			BaseOverride:   []string{"java"},
			Versions:       map[string]string{"java": "17"},
			AptPackages:    []string{"make", "gcc"},
			CustomInstalls: installs,
			CacheBust:      "2026-08-21T07:18:37Z",
			AptRefresh:     "2026-08-21T00:00:00Z",
		}

		// Act
		err := client.stampImageLabels("myproject-claude", tools.Tool{Name: "claude", DefinitionHash: "test-hash"}, opts)

		// Assert
		require.NoError(t, err)
		assert.Contains(t, capturedArgs, "--label="+labelNamespace+"=myproject")
		assert.Contains(t, capturedArgs, "--label="+labelTool+"=claude")
		assert.Contains(t, capturedArgs, "--label="+labelToolDefinition+"=test-hash")
		assert.Contains(t, capturedArgs, "--label="+labelToolVersion+"=21.0.1")
		assert.Contains(t, capturedArgs, "--label="+labelBase+"=java@21.0.1")
		assert.Contains(t, capturedArgs, "--label="+labelVersionArgs+"="+layers.BaseName+"@"+versions.Defaults().Debian+",java@17")
		assert.Contains(t, capturedArgs, "--label="+labelVersionPins+"=java@17", "records only the pinned versions")
		assert.Contains(t, capturedArgs, "--label="+labelApt+"=make,gcc")
		assert.Contains(t, capturedArgs, "--label="+labelCustomInstalls+"=helm,golangci-lint")
		assert.Contains(t, capturedArgs, "--label="+labelCustomInstallsHash+"="+agentichome.CustomInstallsHash(installs))
		assert.Contains(t, capturedArgs, "--label="+labelCacheBust+"=2026-08-21T07:18:37Z")
		assert.Contains(t, capturedArgs, "--label="+labelAptRefreshed+"=2026-08-21T00:00:00Z")
		assert.True(t, hasArgWithPrefix(capturedArgs, "--label="+labelBuilt+"="))
		assert.True(t, hasArgWithPrefix(capturedArgs, "--label="+labelCLIVersion+"="))
	})

	t.Run("marks a skipped install checksum", func(t *testing.T) {
		// Arrange
		stubDockerRunFixed(t, client, "1.0.0\n", nil)
		opts := toolimage.BuildOptions{SkipInstallChecksum: true}

		// Act
		err := client.stampImageLabels("agentic-claude", tools.Tool{Name: "claude"}, opts)

		// Assert
		require.NoError(t, err)
		assert.Contains(t, capturedArgs, "--label="+labelInstallChecksumSkipped+"=true")
	})

	t.Run("omits labels for unset options and a failed version detection", func(t *testing.T) {
		// Arrange
		stubDockerRunFixed(t, client, "", fmt.Errorf("version script not found"))

		// Act
		err := client.stampImageLabels("agentic-claude", tools.Tool{Name: "claude"}, toolimage.BuildOptions{})

		// Assert
		require.NoError(t, err)
		unset := []string{
			labelToolDefinition,
			labelToolVersion,
			labelApt,
			labelCustomInstalls,
			labelCacheBust,
			labelInstallChecksumSkipped,
		}
		for _, key := range unset {
			assert.False(t, hasArgWithPrefix(capturedArgs, "--label="+key+"="), "unexpected %s label in args", key)
		}
	})
}

func TestRecordedTool(t *testing.T) {
	home := t.TempDir()
	defined := agenticrc.Tool{
		Name: "testtool",
		Install: agenticrc.ToolInstall{
			URL:            "https://example.test/install.sh",
			Checksum:       strings.Repeat("a", 64),
			VersionCommand: "testtool --version",
		},
	}
	require.NoError(t, agentichome.SaveCustomTool(home, defined))

	for _, tc := range []struct {
		name    string
		tool    string
		info    *ImageInfo
		want    tools.Tool
		wantErr string
	}{
		{
			name: "a custom tool is the definition its image records",
			tool: "testtool",
			info: &ImageInfo{DefinitionHash: agentichome.CustomToolHash(defined)},
			want: tools.FromConfig(defined),
		},
		{
			name:    "an image without the label is refused",
			tool:    "testtool",
			info:    &ImageInfo{},
			wantErr: "no stored definition of testtool",
		},
		{
			name:    "an image that isn't built is refused",
			tool:    "testtool",
			wantErr: "no stored definition of testtool",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			tool, err := RecordedTool(tc.tool, tc.info, home)

			// Assert
			if tc.wantErr != "" {
				require.ErrorContains(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, tool)
		})
	}
}
