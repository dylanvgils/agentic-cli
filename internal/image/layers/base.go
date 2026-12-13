package layers

import (
	"github.com/dylanvgils/agentic-cli/internal/image/buildsteps"
	df "github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
)

// baseLayer returns the Debian base layer at version.
func baseLayer(version string) Layer {
	return Layer{
		Name:        BaseName,
		Title:       "Debian",
		Version:     version,
		AptPackages: BasePackages(),
	}
}

// BasePackages returns the apt packages installed on every image, regardless of extras or user configuration.
func BasePackages() []string {
	return []string{
		"curl",
		"wget",
		"git",
		"gpg",
		"ca-certificates",
		"tzdata",
		"jq",
		"python3",
	}
}

// BaseStage returns the base stage at version from registry, installing pkgs.
func BaseStage(version, registry string, pkgs []string) df.Stage {
	versionArg := df.Arg{Key: "DEBIAN_VERSION", Default: version}

	image := buildsteps.PrefixImage(registry, "debian", "${DEBIAN_VERSION}")

	return df.NewStage(df.From{Image: image, As: BaseStageName}).
		AddGlobalArg(versionArg).
		Add(df.Env{Key: "DEBIAN_FRONTEND", Value: "noninteractive"}).
		Add(buildsteps.AptInstallRun(pkgs)).
		Build()
}
