package layers

import (
	"path"

	"github.com/dylanvgils/agentic-cli/internal/image/buildsteps"
	df "github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
)

// javaLayer returns the Java layer at version.
func javaLayer(version string) Layer {
	return Layer{
		Name:        JavaName,
		Title:       "Java (Temurin JDK)",
		Version:     version,
		AptPackages: []string{"apt-transport-https"},
		Stage:       javaStage,
		Entrypoint: []df.Block{
			javaTrustBlock(),
			mavenSettingsBlock(),
		},
	}
}

// javaStage installs Temurin JDK ver and the Maven proxy settings template FROM prevStage.
func javaStage(prevStage, ver string) df.Stage {
	versionArg := df.Arg{Key: "JAVA_VERSION", Default: ver}

	return df.NewStage(df.From{Image: prevStage, As: JavaName}).
		Add(versionArg).
		Add(buildsteps.PipefailShell()).
		Add(df.Run{Blocks: []df.Block{
			{
				Comment: "Add Adoptium GPG key",
				Lines: []string{
					`wget -qO - "https://packages.adoptium.net/artifactory/api/gpg/key/public"`,
					`| gpg --dearmor | tee /etc/apt/trusted.gpg.d/adoptium.gpg > /dev/null`,
				},
			},
			{
				Comment: "Add apt repository",
				Lines: []string{
					`echo "deb https://packages.adoptium.net/artifactory/deb $(awk -F= '/^VERSION_CODENAME/{print$2}' /etc/os-release) main"`,
					`| tee /etc/apt/sources.list.d/adoptium.list`,
				},
			},
			{Comment: "Install Temurin JDK and clean up", Chain: true, Lines: []string{
				buildsteps.AptUpdate,
				`apt-get install -yq --no-install-recommends "temurin-${JAVA_VERSION}-jdk"`,
				buildsteps.AptCleanup,
			}},
		}}).
		Add(df.Run{Blocks: []df.Block{
			{
				Comment: "COPY --chmod also sets the mode of parents it creates, so create them first",
				Lines:   []string{"mkdir -p " + path.Dir(mavenSettingsTemplatePath)},
			},
		}}).
		Add(mavenSettingsFile()).
		Add(buildsteps.VersionCheckScript(JavaName, "java --version")).
		Build()
}
