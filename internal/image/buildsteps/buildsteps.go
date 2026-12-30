// Package buildsteps holds the Dockerfile steps the image builders share and renders the scripts they embed.
package buildsteps

import (
	"cmp"
	"strings"

	df "github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
	"github.com/dylanvgils/agentic-cli/internal/image/versions"
)

// PipefailShell makes RUN fail when any command in a pipeline fails.
func PipefailShell() df.Shell {
	return df.Shell{Cmd: []string{"/bin/bash", "-o", "pipefail", "-c"}}
}

// AptInstallRun updates apt, installs pkgs without recommends and cleans up.
func AptInstallRun(pkgs []string) df.Run {
	return df.Run{Blocks: []df.Block{
		{Lines: []string{AptUpdate}},
		{Lines: append([]string{"apt-get install -yq --no-install-recommends"}, pkgs...)},
		{Lines: []string{AptCleanup}},
	}}
}

// VersionCheckScript writes the version-check helper script for name that runs command.
func VersionCheckScript(name, command string) df.Heredoc {
	return df.Heredoc{
		Dest:  "/usr/local/bin/" + VersionScript(name),
		Lines: []string{"#!/bin/sh", command},
	}
}

// VersionScript returns the filename of name's version-check helper script.
func VersionScript(name string) string {
	return "agentic-version-" + name
}

// PrefixImage builds "image:tag", prefixed with registry when non-empty (e.g. "myregistry.example.com/node:24").
func PrefixImage(registry, image, tag string) string {
	ref := image + ":" + tag
	if registry == "" {
		return ref
	}
	return strings.TrimRight(registry, "/") + "/" + ref
}

// AquaInstall installs the pinned aqua release after checking its checksum.
func AquaInstall() []df.Instruction {
	return []df.Instruction{
		df.Arg{Key: "AQUA_VERSION", Default: versions.Defaults().Aqua},
		df.Arg{Key: "AQUA_CHECKSUM_AMD64", Default: versions.DefaultChecksums().AquaAmd64},
		df.Arg{Key: "AQUA_CHECKSUM_ARM64", Default: versions.DefaultChecksums().AquaArm64},
		df.Arg{Key: "TARGETARCH"},
		PipefailShell(),
		df.Run{Blocks: []df.Block{
			{
				Comment: "Pick the pinned checksum for this arch",
				Lines: []string{
					`case "${TARGETARCH}" in`,
					`amd64)  AQUA_SHA="${AQUA_CHECKSUM_AMD64}" ;;`,
					`arm64)  AQUA_SHA="${AQUA_CHECKSUM_ARM64}" ;;`,
					`*)      echo "Unsupported arch: ${TARGETARCH}" && exit 1 ;;`,
					`esac`,
				},
			},
			{Comment: "Download, verify and install aqua", Chain: true, Lines: []string{
				`curl -fsSL "https://github.com/aquaproj/aqua/releases/download/v${AQUA_VERSION}/aqua_linux_${TARGETARCH}.tar.gz" -o /tmp/aqua.tar.gz`,
				`echo "${AQUA_SHA}  /tmp/aqua.tar.gz" | sha256sum -c --quiet -`,
				`echo "aqua archive checksum verified OK"`,
				`tar -C /usr/local/bin -xzf /tmp/aqua.tar.gz aqua`,
				`rm /tmp/aqua.tar.gz`,
			}},
		}},
	}
}

// DebianImageFor returns registry's debian image at version, else the default one.
func DebianImageFor(registry, version string) string {
	defaults := versions.Defaults()
	return PrefixImage(registry, "debian", cmp.Or(version, defaults.Debian))
}

// BusyboxImageFor returns the busybox image name optionally prefixed with registry.
func BusyboxImageFor(registry string) string {
	defaults := versions.Defaults()
	return PrefixImage(registry, "busybox", defaults.Busybox)
}
