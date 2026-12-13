package layers

import (
	"github.com/dylanvgils/agentic-cli/internal/image/buildsteps"
	df "github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
)

// dotnetLayer returns the .NET layer at version.
func dotnetLayer(version string) Layer {
	return Layer{
		Name:        DotnetName,
		Title:       ".NET",
		Version:     version,
		AptPackages: []string{"apt-transport-https"},
		Stage:       dotnetStage,
	}
}

// dotnetStage installs the .NET SDK ver FROM prevStage.
func dotnetStage(prevStage, ver string) df.Stage {
	versionArg := df.Arg{Key: "DOTNET_VERSION", Default: ver}

	return df.NewStage(df.From{Image: prevStage, As: DotnetName}).
		Add(versionArg).
		Add(df.Run{Blocks: []df.Block{
			{
				Comment: "Add dotnet repository",
				Lines:   []string{`wget "https://packages.microsoft.com/config/debian/$(. /etc/os-release && echo ${VERSION_ID})/packages-microsoft-prod.deb"`},
			},
			{Lines: []string{`dpkg -i packages-microsoft-prod.deb`}},
			{Lines: []string{`rm packages-microsoft-prod.deb`}},
			{
				Comment: "Normalise version for apt package name",
				Lines: []string{
					`case "${DOTNET_VERSION}" in`,
					`*.*) ;;`,
					`*) DOTNET_VERSION="${DOTNET_VERSION}.0" ;;`,
					`esac`,
				},
			},
			{Comment: "Install dotnet SDK and clean up", Chain: true, Lines: []string{
				buildsteps.AptUpdate,
				`apt-get install -yq --no-install-recommends "dotnet-sdk-${DOTNET_VERSION}"`,
				buildsteps.AptCleanup,
			}},
		}}).
		Add(buildsteps.VersionCheckScript(DotnetName, "dotnet --version")).
		Build()
}
