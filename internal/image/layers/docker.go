package layers

import (
	"github.com/dylanvgils/agentic-cli/internal/image/buildsteps"
	df "github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
)

// dockerLayer returns the Docker CLI layer at version.
func dockerLayer(version string) Layer {
	return Layer{
		Name:    DockerName,
		Title:   "Docker CLI",
		Version: version,
		Stage:   dockerStage,
	}
}

// dockerStage installs the Docker CLI ver with buildx and compose FROM prevStage.
func dockerStage(prevStage, ver string) df.Stage {
	versionArg := df.Arg{Key: "DOCKER_VERSION", Default: ver}

	return df.NewStage(df.From{Image: prevStage, As: DockerName}).
		Add(versionArg).
		Add(buildsteps.PipefailShell()).
		Add(dockerCLIRun()).
		Add(buildsteps.VersionCheckScript(DockerName, "docker --version")).
		Build()
}

// dockerCLIRun installs the newest docker-ce-cli matching DOCKER_VERSION, with buildx and compose.
func dockerCLIRun() df.Run {
	return df.Run{Blocks: []df.Block{
		{Comment: "Add Docker GPG key", Chain: true, Lines: []string{
			`install -m 0755 -d /etc/apt/keyrings`,
			`curl -fsSL "https://download.docker.com/linux/debian/gpg" -o /etc/apt/keyrings/docker.asc`,
			`chmod a+r /etc/apt/keyrings/docker.asc`,
		}},
		{
			Comment: "Add apt repository in deb822 format",
			Lines: []string{
				`printf '%s\n'`,
				`'Types: deb'`,
				`'URIs: https://download.docker.com/linux/debian'`,
				`"Suites: $(. /etc/os-release && echo "${VERSION_CODENAME}")"`,
				`'Components: stable'`,
				`"Architectures: $(dpkg --print-architecture)"`,
				`'Signed-By: /etc/apt/keyrings/docker.asc'`,
				`> /etc/apt/sources.list.d/docker.sources`,
			},
		},
		{Lines: []string{buildsteps.AptUpdate}},
		{
			Comment: "Resolve the newest docker-ce-cli release matching DOCKER_VERSION",
			Lines: []string{
				`CLI_VERSION="$(apt-cache madison docker-ce-cli`,
				`| awk -v v="5:${DOCKER_VERSION}" 'index($3, v ".") == 1 || index($3, v "-") == 1 { print $3; exit }')"`,
			},
		},
		{Lines: []string{
			`if [ -z "${CLI_VERSION}" ]; then`,
			`echo "No docker-ce-cli release found for ${DOCKER_VERSION}" >&2;`,
			`exit 1;`,
			`fi`,
		}},
		{Comment: "Install Docker CLI and plugins and clean up", Chain: true, Lines: []string{
			`apt-get install -yq --no-install-recommends "docker-ce-cli=${CLI_VERSION}" docker-buildx-plugin docker-compose-plugin`,
			buildsteps.AptCleanup,
		}},
	}}
}
