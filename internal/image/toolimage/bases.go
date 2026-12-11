package toolimage

import (
	"cmp"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	df "github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
	"github.com/dylanvgils/agentic-cli/internal/image/versions"
)

// knownExtras lists the supported extra base layers in alphabetical order.
var knownExtras = []string{LayerDocker, LayerDotnet, LayerGo, LayerJava, LayerNode}

// LayerFlagDesc maps each runtime layer name to the human-readable label used in its CLI flag description.
var LayerFlagDesc = map[string]string{
	BaseLayer:   "Debian",
	LayerDocker: "Docker CLI",
	LayerNode:   "Node.js",
	LayerDotnet: ".NET",
	LayerGo:     "Go",
	LayerJava:   "Java (Temurin JDK)",
}

// DebianImageFor returns the standalone debian image used for apt verification, optionally prefixed with registry.
func DebianImageFor(registry string) string {
	return prefixImage(registry, "debian", versions.Defaults().Debian)
}

// BusyboxImageFor returns the busybox image name optionally prefixed with registry.
func BusyboxImageFor(registry string) string {
	return prefixImage(registry, "busybox", versions.Defaults().Busybox)
}

// KnownLayers returns all runtime layers in registration order: base first, then extras.
func KnownLayers() []string {
	return append([]string{BaseLayer}, knownExtras...)
}

// KnownExtras returns the extra base layers --base accepts, in alphabetical order.
func KnownExtras() []string {
	return slices.Clone(knownExtras)
}

// BuildLayers returns the ordered layers for a build: the base layer followed by the requested extras.
func BuildLayers(extras []string) []string {
	return append([]string{BaseLayer}, extras...)
}

// DefaultLayerVersion returns the default version of runtime layer name, or "" for unknown names.
func DefaultLayerVersion(name string) string {
	defaults := versions.Defaults()
	return layerVersion(defaults, name)
}

// layerVersion returns v's version of runtime layer name, or "" for unknown names.
func layerVersion(v versions.Versions, name string) string {
	switch name {
	case BaseLayer:
		return v.Debian
	case LayerNode:
		return v.Node
	case LayerJava:
		return v.Java
	case LayerDotnet:
		return v.Dotnet
	case LayerGo:
		return v.Go
	case LayerDocker:
		return v.Docker
	default:
		return ""
	}
}

// prefixImage builds "image:tag", prefixed with registry when non-empty (e.g. "myregistry.example.com/node:24").
func prefixImage(registry, image, tag string) string {
	ref := image + ":" + tag
	if registry == "" {
		return ref
	}
	return strings.TrimRight(registry, "/") + "/" + ref
}

// extraStage returns the stage for a named extra layer (docker, dotnet, go, java, node), built FROM prevStage; ver overrides the default version.
func extraStage(name, prevStage, ver string) (df.Stage, error) {
	switch name {
	case LayerDocker:
		return dockerStage(prevStage, ver), nil
	case LayerDotnet:
		return dotnetStage(prevStage, ver), nil
	case LayerGo:
		return goStage(prevStage, ver), nil
	case LayerJava:
		return javaStage(prevStage, ver), nil
	case LayerNode:
		return nodeStage(prevStage, ver), nil
	default:
		return df.Stage{}, fmt.Errorf("unknown base %q (valid: %s)", name, strings.Join(knownExtras, ", "))
	}
}

// debianStage returns the foundational debian base stage; ver overrides the DEBIAN_VERSION build arg default.
func debianStage(ver, registry string, pkgs []string) df.Stage {
	versionArg := df.Arg{Key: "DEBIAN_VERSION", Default: cmp.Or(ver, versions.Defaults().Debian)}

	image := prefixImage(registry, "debian", "${DEBIAN_VERSION}")

	return df.NewStage(df.From{Image: image, As: baseStageName}).
		AddGlobalArg(versionArg).
		Add(df.Env{Key: "DEBIAN_FRONTEND", Value: "noninteractive"}).
		Add(aptInstallRun(pkgs)).
		Build()
}

// nodeStage returns the NVM-based Node.js extra stage; ver overrides the NODE_VERSION build arg default.
func nodeStage(prevStage, ver string) df.Stage {
	versionArg := df.Arg{Key: "NODE_VERSION", Default: cmp.Or(ver, versions.Defaults().Node)}

	nvmArg := df.Arg{Key: "NVM_VERSION", Default: versions.Defaults().Nvm}
	nvmChecksumArg := df.Arg{Key: "NVM_CHECKSUM", Default: versions.DefaultChecksums().Nvm}

	return df.NewStage(df.From{Image: prevStage, As: LayerNode}).
		Add(versionArg).
		Add(nvmArg).
		Add(nvmChecksumArg).
		Add(df.Env{Key: "NVM_DIR", Value: "/usr/local/nvm"}).
		Add(pipefailShell).
		Add(df.Run{Blocks: []df.Block{
			{Lines: []string{`mkdir -p "$NVM_DIR"`}},
			{Comment: "Download, verify and install NVM", Chain: true, Lines: []string{
				`curl -fsSL "https://raw.githubusercontent.com/nvm-sh/nvm/v${NVM_VERSION}/install.sh" -o /tmp/nvm_install.sh`,
				`echo "${NVM_CHECKSUM}  /tmp/nvm_install.sh" | sha256sum -c --quiet -`,
				`echo "nvm install script checksum verified OK"`,
				`NVM_DIR="$NVM_DIR" bash /tmp/nvm_install.sh`,
				`rm /tmp/nvm_install.sh`,
			}},
			{Comment: "Install Node.js and symlink to /usr/local/bin", Chain: true, Lines: []string{
				`. "$NVM_DIR/nvm.sh"`,
				`nvm install "${NODE_VERSION}"`,
				`nvm alias default "${NODE_VERSION}"`,
				`NODE_BIN="$(nvm which default | xargs dirname)"`,
				`ln -sf "$NODE_BIN/node" /usr/local/bin/node`,
				`ln -sf "$NODE_BIN/npm"  /usr/local/bin/npm`,
				`ln -sf "$NODE_BIN/npx"  /usr/local/bin/npx`,
				`nvm cache clear`,
			}},
		}}).
		Add(versionCheckScript(LayerNode, "node --version")).
		Build()
}

// customInstallsStage builds one RUN per declared custom install; applied unconditionally, not gated by a --<name> flag like the extras.
func customInstallsStage(prevStage string, installs []agenticrc.CustomInstall) df.Stage {
	stage := df.NewStage(df.From{Image: prevStage, As: "custom-installs"}).
		Add(pipefailShell)
	for _, install := range installs {
		blocks := make([]df.Block, len(install.Run))
		for i, line := range install.Run {
			blocks[i] = df.Block{Lines: []string{line}}
		}
		blocks[0].Comment = install.Name
		stage.Add(df.Run{Blocks: blocks})
	}
	return stage.Build()
}

func javaStage(prevStage, ver string) df.Stage {
	versionArg := df.Arg{Key: "JAVA_VERSION", Default: cmp.Or(ver, versions.Defaults().Java)}

	return df.NewStage(df.From{Image: prevStage, As: LayerJava}).
		Add(versionArg).
		Add(pipefailShell).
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
				aptUpdate,
				`apt-get install -yq --no-install-recommends "temurin-${JAVA_VERSION}-jdk"`,
				aptCleanup,
			}},
		}}).
		Add(df.Run{Blocks: []df.Block{
			{
				Comment: "COPY --chmod also sets the mode of parents it creates, so create them first",
				Lines:   []string{"mkdir -p " + path.Dir(mavenSettingsTemplatePath)},
			},
		}}).
		Add(mavenSettingsFile()).
		Add(versionCheckScript(LayerJava, "java --version")).
		Build()
}

func dotnetStage(prevStage, ver string) df.Stage {
	versionArg := df.Arg{Key: "DOTNET_VERSION", Default: cmp.Or(ver, versions.Defaults().Dotnet)}

	return df.NewStage(df.From{Image: prevStage, As: LayerDotnet}).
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
				aptUpdate,
				`apt-get install -yq --no-install-recommends "dotnet-sdk-${DOTNET_VERSION}"`,
				aptCleanup,
			}},
		}}).
		Add(versionCheckScript(LayerDotnet, "dotnet --version")).
		Build()
}

func goStage(prevStage, ver string) df.Stage {
	versionArg := df.Arg{Key: "GO_VERSION", Default: cmp.Or(ver, versions.Defaults().Go)}

	return df.NewStage(df.From{Image: prevStage, As: LayerGo}).
		Add(versionArg).
		Add(df.Arg{Key: "TARGETARCH"}).
		Add(pipefailShell).
		Add(goInstallRun()).
		Add(df.Env{Key: "PATH", Value: "${PATH}:/usr/local/go/bin"}).
		Add(versionCheckScript(LayerGo, "go version")).
		Build()
}

// dockerStage installs the Docker CLI with buildx and compose; the daemon runs in the --dind sidecar.
func dockerStage(prevStage, ver string) df.Stage {
	versionArg := df.Arg{Key: "DOCKER_VERSION", Default: cmp.Or(ver, versions.Defaults().Docker)}

	return df.NewStage(df.From{Image: prevStage, As: LayerDocker}).
		Add(versionArg).
		Add(pipefailShell).
		Add(dockerCLIRun()).
		Add(versionCheckScript(LayerDocker, "docker --version")).
		Build()
}

// goInstallRun downloads Go for the target arch, verifies it against the official checksum and installs it.
func goInstallRun() df.Run {
	return df.Run{Blocks: []df.Block{
		{
			Comment: "Map Docker arch to Go arch",
			Lines: []string{
				`case "${TARGETARCH}" in`,
				`amd64)  GO_ARCH=amd64  ;;`,
				`arm64)  GO_ARCH=arm64  ;;`,
				`arm)    GO_ARCH=armv6l ;;`,
				`*)      echo "Unsupported arch: ${TARGETARCH}" && exit 1 ;;`,
				`esac`,
			},
		},
		{Comment: "Source os-release for PRETTY_NAME", Lines: []string{`. /etc/os-release`}},
		{
			Comment: "Fetch checksum from the official API",
			Lines: []string{
				`EXPECTED_SHA=$(curl -fsSL "https://go.dev/dl/?mode=json&include=all"`,
				`| jq -r --arg ver "go${GO_VERSION}"`,
				`--arg arch "${GO_ARCH}"`,
				`'.[].files[] | select(.version == $ver and .os == "linux" and .arch == $arch and .kind == "archive") | .sha256')`,
			},
		},
		{Lines: []string{`echo "Installing Go ${GO_VERSION} on ${PRETTY_NAME} (${GO_ARCH})"`}},
		{Lines: []string{`echo "Expected SHA256: ${EXPECTED_SHA}"`}},
		{Comment: "Download and verify", Chain: true, Lines: []string{
			`TARBALL="go${GO_VERSION}.linux-${GO_ARCH}.tar.gz"`,
			`curl -fsSL "https://go.dev/dl/${TARBALL}" -o /tmp/go.tar.gz`,
			`echo "${EXPECTED_SHA}  /tmp/go.tar.gz" | sha256sum -c --quiet -`,
			`echo "go archive checksum verified OK"`,
		}},
		{Comment: "Install and clean up", Chain: true, Lines: []string{
			`tar -C /usr/local -xzf /tmp/go.tar.gz`,
			`rm /tmp/go.tar.gz`,
		}},
	}}
}

// dockerCLIRun installs the newest docker-ce-cli release matching DOCKER_VERSION with buildx and compose from Docker's apt repo.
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
		{Lines: []string{aptUpdate}},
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
			aptCleanup,
		}},
	}}
}
