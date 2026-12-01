package tools

import (
	df "github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
)

const (
	// aquaBuildStage installs the aqua packages; only its copied binaries reach the image.
	aquaBuildStage = "aqua"

	// aquaOutDir is where aquaBuildStage leaves the package binaries.
	aquaOutDir = "/out"

	// aquaConfigDir holds the generated aqua.yaml; aqua reads it from the working directory.
	aquaConfigDir = "/opt/aqua-config"
)

// aquaStage installs a pinned, checksum-verified aqua and copies the real binaries of packages into aquaOutDir.
func aquaStage(prevStage string, packages []string) df.Stage {
	return df.NewStage(df.From{Image: prevStage, As: aquaBuildStage}).
		Add(df.Arg{Key: "AQUA_VERSION", Default: DefaultVersions.Aqua}).
		Add(df.Arg{Key: "AQUA_CHECKSUM_AMD64", Default: defaultChecksums.AquaAmd64}).
		Add(df.Arg{Key: "AQUA_CHECKSUM_ARM64", Default: defaultChecksums.AquaArm64}).
		Add(df.Arg{Key: "TARGETARCH"}).
		Add(pipefailShell).
		Add(df.Env{Key: "AQUA_ROOT_DIR", Value: "/opt/aqua"}).
		Add(df.Run{Blocks: []df.Block{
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
		}}).
		Add(df.Heredoc{
			Dest:  aquaConfigDir + "/aqua.yaml",
			Mode:  "0644",
			Lines: aquaConfig(packages),
		}).
		Add(df.Workdir{Path: aquaConfigDir}).
		Add(df.Run{Blocks: []df.Block{
			{Comment: "Install the packages and copy their binaries out of aqua's shims", Lines: []string{
				"aqua cp -o " + aquaOutDir,
			}},
		}}).
		Build()
}

// aquaPackagesStage copies the binaries aquaStage installed onto prevStage.
func aquaPackagesStage(prevStage string) df.Stage {
	return df.NewStage(df.From{Image: prevStage, As: "aqua-packages"}).
		Add(df.Copy{From: aquaBuildStage, Src: aquaOutDir + "/", Dest: "/usr/local/bin/"}).
		Build()
}

// aquaConfig returns the aqua.yaml lines for packages: the pinned standard registry, with checksum verification on.
// It doesn't set require_checksum: that needs a checksums lock file, and packages verified by attestations (e.g. golangci-lint) have no checksum.
func aquaConfig(packages []string) []string {
	lines := []string{
		"checksum:",
		"  enabled: true",
		"registries:",
		"  - type: standard",
		"    ref: v" + DefaultVersions.AquaRegistry,
		"packages:",
	}
	for _, pkg := range packages {
		lines = append(lines, "  - name: "+pkg)
	}
	return lines
}
