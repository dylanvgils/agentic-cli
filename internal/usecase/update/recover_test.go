package update

import (
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agentichome"
	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/image/toolimage"
	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams/iostreamstest"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
	"github.com/stretchr/testify/assert"
)

func Test_recoverOpts(t *testing.T) {
	// Arrange
	home := t.TempDir()
	hash := storeCustomInstalls(t, home, agenticrc.CustomInstall{Name: "helm", Run: []string{"echo helm"}})
	info := &docker.ImageInfo{
		Base:               "node@24,java@21",
		RequestedBases:     "java",
		VersionArgs:        "debian@13-slim,node@24,java@17",
		VersionPins:        "java@17,node@22",
		Apt:                "make",
		Aqua:               "example/tool@v1.0.0,example/other@v2.0.0",
		CustomInstalls:     "helm",
		CustomInstallsHash: hash,
	}

	// Act
	result := recoverOpts(home, info, toolimage.BuildOptions{
		Versions:    map[string]string{"node": "24"},
		AptPackages: []string{"cmake"},
	})

	// Assert
	assert.Equal(t, []string{"java"}, result.BaseOverride)
	assert.Equal(t, map[string]string{
		"java": "17",
		"node": "24",
	}, result.Versions, "replays only the pins, a flag or config pin winning; debian takes the current default")
	assert.Equal(t, []string{"make", "cmake"}, result.AptPackages)
	assert.Equal(t, []string{"example/tool@v1.0.0", "example/other@v2.0.0"}, result.AquaPackages)
	assert.Equal(t, []agenticrc.CustomInstall{{Name: "helm", Run: []string{"echo helm"}}}, result.CustomInstalls)
}

func Test_recoverCustomInstalls(t *testing.T) {
	configHelm := agenticrc.CustomInstall{Name: "helm", Run: []string{"echo config"}}

	t.Run("stored installs win over config", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		hash := storeCustomInstalls(t, home, agenticrc.CustomInstall{Name: "helm", Run: []string{"echo helm"}})

		// Act
		installs := recoverCustomInstalls(home, &docker.ImageInfo{
			CustomInstalls:     "helm",
			CustomInstallsHash: hash,
		}, []agenticrc.CustomInstall{
			configHelm,
		})

		// Assert
		assert.Equal(t, []agenticrc.CustomInstall{{Name: "helm", Run: []string{"echo helm"}}}, installs)
	})

	t.Run("image without custom installs ignores config", func(t *testing.T) {
		// Act
		installs := recoverCustomInstalls(t.TempDir(), &docker.ImageInfo{}, []agenticrc.CustomInstall{configHelm})

		// Assert
		assert.Empty(t, installs)
	})

	t.Run("unstored installs are looked up by name in config", func(t *testing.T) {
		// Arrange
		info := &docker.ImageInfo{
			Image:              "agentic-claude",
			CustomInstalls:     "helm",
			CustomInstallsHash: agentichome.CustomInstallsHash([]agenticrc.CustomInstall{configHelm}),
		}

		// Act
		installs := recoverCustomInstalls(t.TempDir(), info, []agenticrc.CustomInstall{{Name: "kubectl"}, configHelm})

		// Assert
		assert.Equal(t, []agenticrc.CustomInstall{configHelm}, installs)
	})

	t.Run("names missing from config are dropped with a warning", func(t *testing.T) {
		// Arrange
		errLog := iostreamstest.StubErr(t)
		info := &docker.ImageInfo{Image: "agentic-claude", CustomInstalls: "helm,terraform"}

		// Act
		installs := recoverCustomInstalls(t.TempDir(), info, []agenticrc.CustomInstall{configHelm})

		// Assert
		assert.Equal(t, []agenticrc.CustomInstall{configHelm}, installs)
		assert.Contains(t, errLog.String(), "agentic-claude: custom installs terraform not found")
	})
}

func Test_mergeVersions(t *testing.T) {
	for _, tc := range []struct {
		name      string
		recovered map[string]string
		overrides map[string]string
		want      map[string]string
	}{
		{
			name:      "overrides win over recovered",
			recovered: map[string]string{"node": "24", "java": "17"},
			overrides: map[string]string{"java": "21"},
			want:      map[string]string{"node": "24", "java": "21"},
		},
		{
			name:      "empty override values are ignored",
			recovered: map[string]string{"node": "24"},
			overrides: map[string]string{"node": "", "java": "17"},
			want:      map[string]string{"node": "24", "java": "17"},
		},
		{
			name:      "no recovered values returns overrides",
			overrides: map[string]string{"java": "17"},
			want:      map[string]string{"java": "17"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			result := mergeVersions(tc.recovered, tc.overrides)

			// Assert
			assert.Equal(t, tc.want, result)
		})
	}
}

func Test_hasNewAptPackages(t *testing.T) {
	for _, tc := range []struct {
		name      string
		requested []string
		want      bool
	}{
		{name: "all packages in existing returns false", requested: []string{"make", "gcc"}},
		{name: "new package returns true", requested: []string{"make", "curl"}, want: true},
		{name: "empty requested returns false"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			result := hasNewAptPackages(tc.requested, []string{"make", "gcc", "jq"})

			// Assert
			assert.Equal(t, tc.want, result)
		})
	}
}
