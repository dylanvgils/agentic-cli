package layers

import (
	df "github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
	"github.com/dylanvgils/agentic-cli/internal/image/versions"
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

// DebianImageFor returns the standalone debian image used for apt verification, optionally prefixed with registry.
func DebianImageFor(registry string) string {
	defaults := versions.Defaults()
	return PrefixImage(registry, "debian", defaults.Debian)
}

// BusyboxImageFor returns the busybox image name optionally prefixed with registry.
func BusyboxImageFor(registry string) string {
	defaults := versions.Defaults()
	return PrefixImage(registry, "busybox", defaults.Busybox)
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

	image := PrefixImage(registry, "debian", "${DEBIAN_VERSION}")

	return df.NewStage(df.From{Image: image, As: BaseStageName}).
		AddGlobalArg(versionArg).
		Add(df.Env{Key: "DEBIAN_FRONTEND", Value: "noninteractive"}).
		Add(AptInstallRun(pkgs)).
		Build()
}
