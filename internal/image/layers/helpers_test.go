package layers

import (
	"os"
	"strings"
	"testing"

	df "github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
	"github.com/dylanvgils/agentic-cli/internal/image/versions"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAptInstallRun(t *testing.T) {
	// Act
	run := AptInstallRun([]string{"curl", "wget"})

	// Assert
	stage := df.NewStage(df.From{Image: "scratch"}).Add(run).Build()
	result := renderStage(stage)
	assert.Contains(t, result, "apt-get update -yq")
	assert.Contains(t, result, "apt-get install -yq --no-install-recommends")
	assert.Contains(t, result, "curl")
	assert.Contains(t, result, "wget")
	assert.Contains(t, result, "rm -rf /var/lib/apt/lists/*")
}

func TestAquaInstall(t *testing.T) {
	// Act
	instructions := AquaInstall()

	// Assert
	stage := df.NewStage(df.From{Image: "base", As: "aqua"}).Add(instructions...).Build()
	rendered := renderStage(stage)
	for _, want := range []string{
		"ARG AQUA_VERSION=" + versions.Defaults().Aqua,
		"ARG AQUA_CHECKSUM_AMD64=" + versions.DefaultChecksums().AquaAmd64,
		"ARG AQUA_CHECKSUM_ARM64=" + versions.DefaultChecksums().AquaArm64,
		`SHELL ["/bin/bash", "-o", "pipefail", "-c"]`,
		`sha256sum -c --quiet -`,
		"tar -C /usr/local/bin -xzf /tmp/aqua.tar.gz aqua",
	} {
		assert.Contains(t, rendered, want)
	}
}

func TestPrefixImage(t *testing.T) {
	for _, tc := range []struct {
		name     string
		registry string
		want     string
	}{
		{name: "empty registry returns image:tag unchanged", want: "node:24-bookworm-slim"},
		{
			name:     "registry prepended with slash",
			registry: "registry.example.test",
			want:     "registry.example.test/node:24-bookworm-slim",
		},
		{
			name:     "trailing slash on registry is stripped",
			registry: "registry.example.test/",
			want:     "registry.example.test/node:24-bookworm-slim",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			result := PrefixImage(tc.registry, "node", "24-bookworm-slim")

			// Assert
			assert.Equal(t, tc.want, result)
		})
	}
}

func TestVersionCheckScript(t *testing.T) {
	// Act
	script := VersionCheckScript("example", "example --version")

	// Assert
	assert.Equal(t, df.Heredoc{
		Dest:  "/usr/local/bin/agentic-version-example",
		Lines: []string{"#!/bin/sh", "example --version"},
	}, script)
}

// renderStage renders stage alone.
func renderStage(stage df.Stage) string {
	return df.File{Stages: []df.Stage{stage}}.Render()
}

// printVars is a scripttest probe that prints NAME=value for each var.
func printVars(names ...string) string {
	return `for name in ` + strings.Join(names, " ") + `; do echo "$name=${!name:-}"; done`
}

// readFile returns path's content.
func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)

	return string(data)
}

// resetFiles removes paths a previous subtest left behind.
func resetFiles(t *testing.T, paths ...string) {
	t.Helper()
	for _, path := range paths {
		require.NoError(t, os.RemoveAll(path))
	}
}
