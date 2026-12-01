package tools

import (
	"testing"

	df "github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
	"github.com/stretchr/testify/assert"
)

func Test_aquaStage(t *testing.T) {
	// Act
	stage := aquaStage("base", []string{"example/tool@v1.0.0"})
	result := renderStage(stage)

	// Assert
	assert.Equal(t, df.From{Image: "base", As: "aqua"}, stage.From)
	for _, want := range []string{
		"ARG AQUA_VERSION=" + DefaultVersions.Aqua,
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
		"    ref: v" + DefaultVersions.AquaRegistry,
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
		"ARG AQUA_VERSION=" + DefaultVersions.Aqua,
		"ARG AQUA_CHECKSUM_AMD64=" + defaultChecksums.AquaAmd64,
		"ARG AQUA_CHECKSUM_ARM64=" + defaultChecksums.AquaArm64,
		`sha256sum -c --quiet -`,
		"ENV HOME=/tmp/aqua",
		"ENV AQUA_ROOT_DIR=/tmp/aqua/root",
		"ENV AQUA_LOG_LEVEL=warn",
		"WORKDIR /tmp/aqua",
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
	assert.Equal(t, []string{"example/tool@v1.0.0", "example/other@2.0.0", "example/third@v3.0.0"}, result)
}
