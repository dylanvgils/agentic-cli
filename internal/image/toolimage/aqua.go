package toolimage

import (
	"fmt"
	"strings"

	df "github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
	"github.com/dylanvgils/agentic-cli/internal/image/layers"
	"github.com/dylanvgils/agentic-cli/internal/image/versions"
	"gopkg.in/yaml.v3"
)

const (
	// aquaBuildStage installs the aqua packages; only its copied binaries reach the image.
	aquaBuildStage = "aqua"

	// aquaOutDir is where aquaBuildStage leaves the package binaries.
	aquaOutDir = "/out"

	// aquaConfigDir holds the generated aqua.yaml; aqua reads it from the working directory.
	aquaConfigDir = "/opt/aqua-config"

	// aquaUnknownVersion is the version `aqua generate` prints when it can't look up the latest one.
	aquaUnknownVersion = "[SET PACKAGE VERSION]"
)

// aquaUpdateVars are the values aqua-update.sh references.
type aquaUpdateVars struct {
	LogMarker string
}

// AquaPackage is an aqua registry package as `aqua generate --detail` describes it.
type AquaPackage struct {
	Name        string
	Version     string
	Description string
	Link        string
}

// GenerateAquaDockerfile returns AquaImage's Dockerfile: debian with a pinned, verified aqua.
func GenerateAquaDockerfile(registry string) string {
	defaults := versions.Defaults()
	base := layers.BaseStage(defaults.Debian, registry, []string{"ca-certificates", "curl"})
	runScript := renderScript("aqua-run.sh", nil)
	updateScript := renderScript("aqua-update.sh", defaultAquaUpdateVars())
	helper := df.NewStage(df.From{Image: base.From.As, As: AquaImageSuffix}).
		Add(aquaInstall()...).
		Add(df.Env{Key: "HOME", Value: AquaWorkDir}).
		Add(df.Env{Key: "AQUA_ROOT_DIR", Value: AquaWorkDir + "/root"}).
		Add(df.Env{Key: "AQUA_LOG_LEVEL", Value: "warn"}).
		Add(df.Heredoc{Dest: AquaRun, Lines: runScript}).
		Add(df.Heredoc{Dest: AquaUpdate, Lines: updateScript}).
		Add(df.Workdir{Path: AquaWorkDir}).
		Build()
	return df.File{Stages: []df.Stage{base, helper}}.Render()
}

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

// ParseAquaUpdate splits AquaUpdate's output into the updated aqua.yaml and aqua's log.
func ParseAquaUpdate(out string) (updated, log string, err error) {
	updated, log, ok := strings.Cut(out, AquaLogMarker+"\n")
	if !ok {
		return "", "", fmt.Errorf("aqua update: unexpected output: %s", out)
	}
	return updated, log, nil
}

// ParseAquaList returns the package names of `aqua list` output, "<registry>,<owner>/<name>" per line.
func ParseAquaList(out string) []string {
	var names []string
	for line := range strings.Lines(out) {
		line = strings.TrimSpace(line)
		if _, name, ok := strings.Cut(line, ","); ok {
			names = append(names, name)
		}
	}
	return names
}

// ParseAquaGenerate returns the packages of `aqua generate --detail` output; a version aqua couldn't look up is empty.
func ParseAquaGenerate(out string) ([]AquaPackage, error) {
	var entries []struct {
		Name        string `yaml:"name"`
		Description string `yaml:"description"`
		Link        string `yaml:"link"`
	}
	if err := yaml.Unmarshal([]byte(out), &entries); err != nil {
		return nil, fmt.Errorf("aqua generate output: %w", err)
	}

	packages := make([]AquaPackage, 0, len(entries))
	for _, entry := range entries {
		name, version, _ := strings.Cut(entry.Name, "@")
		if version == aquaUnknownVersion {
			version = ""
		}
		packages = append(packages, AquaPackage{
			Name:        name,
			Version:     version,
			Description: entry.Description,
			Link:        entry.Link,
		})
	}
	return packages, nil
}

// aquaStage installs a pinned, checksum-verified aqua and copies the real binaries of packages into aquaOutDir.
func aquaStage(prevStage string, packages []string) df.Stage {
	return df.NewStage(df.From{Image: prevStage, As: aquaBuildStage}).
		Add(aquaInstall()...).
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

// aquaInstall installs the pinned aqua release after checking its checksum.
func aquaInstall() []df.Instruction {
	return []df.Instruction{
		df.Arg{Key: "AQUA_VERSION", Default: versions.Defaults().Aqua},
		df.Arg{Key: "AQUA_CHECKSUM_AMD64", Default: versions.DefaultChecksums().AquaAmd64},
		df.Arg{Key: "AQUA_CHECKSUM_ARM64", Default: versions.DefaultChecksums().AquaArm64},
		df.Arg{Key: "TARGETARCH"},
		layers.PipefailShell(),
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

// defaultAquaUpdateVars returns the aquaUpdateVars the aqua image bakes in.
func defaultAquaUpdateVars() aquaUpdateVars {
	return aquaUpdateVars{LogMarker: AquaLogMarker}
}
