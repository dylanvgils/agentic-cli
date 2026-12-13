package layers

import (
	"github.com/dylanvgils/agentic-cli/internal/image/buildsteps"
	df "github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
)

// goLayer returns the Go layer at version.
func goLayer(version string) Layer {
	return Layer{
		Name:    GoName,
		Title:   "Go",
		Version: version,
		Stage:   goStage,
	}
}

// goStage installs Go ver FROM prevStage.
func goStage(prevStage, ver string) df.Stage {
	versionArg := df.Arg{Key: "GO_VERSION", Default: ver}

	return df.NewStage(df.From{Image: prevStage, As: GoName}).
		Add(versionArg).
		Add(df.Arg{Key: "TARGETARCH"}).
		Add(buildsteps.PipefailShell()).
		Add(goInstallRun()).
		Add(df.Env{Key: "PATH", Value: "${PATH}:/usr/local/go/bin"}).
		Add(buildsteps.VersionCheckScript(GoName, "go version")).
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
