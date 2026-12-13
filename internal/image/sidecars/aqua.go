package sidecars

import (
	_ "embed" // for the aqua scripts
	"fmt"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/image/buildsteps"
	df "github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
	"github.com/dylanvgils/agentic-cli/internal/image/layers"
	"github.com/dylanvgils/agentic-cli/internal/image/script"
	"github.com/dylanvgils/agentic-cli/internal/image/versions"
	"gopkg.in/yaml.v3"
)

const (
	// aquaUnknownVersion is the version `aqua generate` prints when it can't look up the latest one.
	aquaUnknownVersion = "[SET PACKAGE VERSION]"
)

// aquaRunScript is AquaRun's script.
//
//go:embed aqua-run.sh
var aquaRunScript string

// aquaUpdateScript is AquaUpdate's script.
//
//go:embed aqua-update.sh
var aquaUpdateScript string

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
	runScript := script.Render("aqua-run.sh", aquaRunScript, nil)
	updateScript := script.Render("aqua-update.sh", aquaUpdateScript, defaultAquaUpdateVars())
	helper := df.NewStage(df.From{Image: base.From.As, As: AquaImageSuffix}).
		Add(buildsteps.AquaInstall()...).
		Add(df.Env{Key: "HOME", Value: AquaWorkDir}).
		Add(df.Env{Key: "AQUA_ROOT_DIR", Value: AquaWorkDir + "/root"}).
		Add(df.Env{Key: "AQUA_LOG_LEVEL", Value: "warn"}).
		Add(df.Heredoc{Dest: AquaRun, Lines: runScript}).
		Add(df.Heredoc{Dest: AquaUpdate, Lines: updateScript}).
		Add(df.Workdir{Path: AquaWorkDir}).
		Build()
	return df.File{Stages: []df.Stage{base, helper}}.Render()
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

// defaultAquaUpdateVars returns the aquaUpdateVars the aqua image bakes in.
func defaultAquaUpdateVars() aquaUpdateVars {
	return aquaUpdateVars{LogMarker: AquaLogMarker}
}
