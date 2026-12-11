package toolimage

import (
	"strings"

	df "github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
	"github.com/dylanvgils/agentic-cli/internal/image/layers"
	"github.com/dylanvgils/agentic-cli/internal/image/versions"
)

const (
	// aquaBuildStage installs the aqua packages; only its copied binaries reach the image.
	aquaBuildStage = "aqua"

	// aquaOutDir is where aquaBuildStage leaves the package binaries.
	aquaOutDir = "/out"

	// aquaConfigDir holds the generated aqua.yaml; aqua reads it from the working directory.
	aquaConfigDir = "/opt/aqua-config"
)

// AquaConfig returns the aqua.yaml aquaStage generates for packages.
func AquaConfig(packages []string) string {
	lines := aquaConfig(packages)
	return strings.Join(lines, "\n") + "\n"
}

// ParseAquaConfig returns each package's version in an aqua.yaml in AquaConfig's format.
func ParseAquaConfig(content string) map[string]string {
	versions := map[string]string{}
	for line := range strings.Lines(content) {
		line = strings.TrimSpace(line)
		entry, ok := strings.CutPrefix(line, "- name:")
		if !ok {
			continue
		}
		entry, _, _ = strings.Cut(entry, " #")
		entry = strings.TrimSpace(entry)
		name, version, _ := strings.Cut(entry, "@")
		versions[name] = version
	}
	return versions
}

// aquaStage installs a pinned, checksum-verified aqua and copies the real binaries of packages into aquaOutDir.
func aquaStage(prevStage string, packages []string) df.Stage {
	return df.NewStage(df.From{Image: prevStage, As: aquaBuildStage}).
		Add(layers.AquaInstall()...).
		Add(df.Env{Key: "AQUA_ROOT_DIR", Value: "/opt/aqua"}).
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
		"    ref: v" + versions.Defaults().AquaRegistry,
		"packages:",
	}
	for _, pkg := range packages {
		lines = append(lines, "  - name: "+pkg)
	}
	return lines
}
