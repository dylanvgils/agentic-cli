package toolimage

import (
	"testing"

	df "github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
	"github.com/dylanvgils/agentic-cli/internal/image/script/scripttest"
	"github.com/dylanvgils/agentic-cli/internal/image/versions"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_aquaStage(t *testing.T) {
	// Act
	stage := aquaStage("base", []string{"example/tool@v1.0.0"})
	result := renderStage(stage)

	// Assert
	assert.Equal(t, df.From{Image: "base", As: "aqua"}, stage.From)
	for _, want := range []string{
		"ARG AQUA_VERSION=" + versions.Defaults().Aqua,
		"ARG AQUA_CHECKSUM_AMD64",
		`SHELL ["/bin/bash", "-o", "pipefail", "-c"]`,
		`sha256sum -c --quiet -`,
		"COPY --chmod=0644 <<'EOF' /opt/aqua-config/aqua.yaml",
		"  - name: example/tool@v1.0.0",
		"WORKDIR /opt/aqua-config",
		"aqua cp -o /out",
	} {
		assert.Contains(t, result, want)
	}
}

func Test_aquaPackagesStage(t *testing.T) {
	// Act
	result := renderStage(aquaPackagesStage("java"))

	// Assert
	assert.Contains(t, result, "FROM java AS aqua-packages")
	assert.Contains(t, result, "COPY --from=aqua /out/ /usr/local/bin/")
}

func Test_aquaConfig(t *testing.T) {
	// Act
	lines := aquaConfig([]string{"example/tool@v1.0.0", "example/other@v2.0.0"})

	// Assert
	assert.Equal(t, []string{
		"checksum:",
		"  enabled: true",
		"registries:",
		"  - type: standard",
		"    ref: v" + versions.Defaults().AquaRegistry,
		"packages:",
		"  - name: example/tool@v1.0.0",
		"  - name: example/other@v2.0.0",
	}, lines)
}

func TestGenerateAquaDockerfile(t *testing.T) {
	// Act
	result := GenerateAquaDockerfile("registry.example.test")

	// Assert
	for _, want := range []string{
		"FROM registry.example.test/debian:${DEBIAN_VERSION} AS base",
		"ca-certificates",
		"curl",
		"FROM base AS aqua",
		"ARG AQUA_VERSION=" + versions.Defaults().Aqua,
		"ENV HOME=/tmp/aqua",
		"ENV AQUA_ROOT_DIR=/tmp/aqua/root",
		"ENV AQUA_LOG_LEVEL=warn",
		"WORKDIR /tmp/aqua",
		"COPY --chmod=0755 <<'EOF' " + AquaRun,
		"COPY --chmod=0755 <<'EOF' " + AquaUpdate,
		"log_marker='" + AquaLogMarker + "'",
	} {
		assert.Contains(t, result, want)
	}
	assert.NotContains(t, result, "aqua cp")
}

func TestParseAquaConfig(t *testing.T) {
	// Arrange
	packages := []string{"example/tool@v1.0.0", "example/other@2.0.0"}
	updated := AquaConfig(packages) + "  - name: example/third@v3.0.0 # added\n"

	// Act
	result := ParseAquaConfig(updated)

	// Assert
	assert.Equal(t, map[string]string{
		"example/tool":  "v1.0.0",
		"example/other": "2.0.0",
		"example/third": "v3.0.0",
	}, result)
}

func TestParseAquaUpdate(t *testing.T) {
	t.Run("splits the updated config from aqua's log", func(t *testing.T) {
		// Act
		updated, log, err := ParseAquaUpdate("updated\n" + AquaLogMarker + "\nwarning\n")

		// Assert
		require.NoError(t, err)
		assert.Equal(t, "updated\n", updated)
		assert.Equal(t, "warning\n", log)
	})

	t.Run("output without the log marker is refused", func(t *testing.T) {
		// Act
		_, _, err := ParseAquaUpdate("garbage")

		// Assert
		require.EqualError(t, err, "aqua update: unexpected output: garbage")
	})
}

func TestParseAquaList(t *testing.T) {
	// Act
	result := ParseAquaList("standard,cli/cli\nstandard,helm/helm\n\nnot a package\n")

	// Assert
	assert.Equal(t, []string{"cli/cli", "helm/helm"}, result)
}

func TestParseAquaGenerate(t *testing.T) {
	t.Run("reads name, version, description and link, with no version where aqua had none", func(t *testing.T) {
		// Arrange
		out := `- name: cli/cli@v2.2.0
  description: 'GitHub''s official command line tool: gh'
  link: https://github.com/cli/cli
- name: example/tool
- name: example/unknown@[SET PACKAGE VERSION]
`

		// Act
		result, err := ParseAquaGenerate(out)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []AquaPackage{
			{
				Name:        "cli/cli",
				Version:     "v2.2.0",
				Description: "GitHub's official command line tool: gh",
				Link:        "https://github.com/cli/cli",
			},
			{Name: "example/tool"},
			{Name: "example/unknown"},
		}, result)
	})

	t.Run("invalid YAML is an error", func(t *testing.T) {
		// Act
		_, err := ParseAquaGenerate("- name: [")

		// Assert
		require.ErrorContains(t, err, "aqua generate output: ")
	})
}

func Test_aquaScripts(t *testing.T) {
	config := "packages:\n  - name: cli/cli\n"
	path := scripttest.StubCommand(t, t.TempDir(), "aqua")

	for _, tc := range []struct {
		name   string
		script string
		vars   any
		stdin  string
		want   string
	}{
		{
			name:   "run exports a token and writes the rest as aqua.yaml",
			script: "aqua-run.sh",
			stdin:  "test-secret\n" + config,
			want:   "token=test-secret\n" + config,
		},
		{
			name:   "run leaves the token unset on an empty first line",
			script: "aqua-run.sh",
			stdin:  "\n" + config,
			want:   "token=unset\n" + config,
		},
		{
			name:   "update exports a token and bumps the rest as aqua.yaml",
			script: "aqua-update.sh",
			vars:   defaultAquaUpdateVars(),
			stdin:  "test-secret\n" + config,
			want:   config + AquaLogMarker + "\ntoken=test-secret\n" + config,
		},
		{
			name:   "update leaves the token unset on an empty first line",
			script: "aqua-update.sh",
			vars:   defaultAquaUpdateVars(),
			stdin:  "\n" + config,
			want:   config + AquaLogMarker + "\ntoken=unset\n" + config,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			out, _ := scripttest.Run(t, scripttest.Script{
				Text:  scriptText(tc.script),
				Vars:  tc.vars,
				Stdin: tc.stdin,
				Probe: "cat aqua.yaml",
				Env:   []string{path},
			})

			// Assert
			assert.Equal(t, tc.want, out)
		})
	}
}
