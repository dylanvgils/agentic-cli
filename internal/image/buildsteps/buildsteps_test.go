package buildsteps

import (
	"testing"

	df "github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
	"github.com/dylanvgils/agentic-cli/internal/image/versions"
	"github.com/stretchr/testify/assert"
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

func TestDebianImageFor(t *testing.T) {
	for _, tc := range []struct {
		name    string
		version string
		want    string
	}{
		{
			name: "takes the default version",
			want: "debian:" + versions.Defaults().Debian,
		},
		{
			name:    "takes a given version",
			version: "12-slim",
			want:    "debian:12-slim",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			result := DebianImageFor("", tc.version)

			// Assert
			assert.Equal(t, tc.want, result)
		})
	}
}

func TestBusyboxImageFor(t *testing.T) {
	// Act
	result := BusyboxImageFor("")

	// Assert
	assert.Equal(t, "busybox:"+versions.Defaults().Busybox, result)
}
