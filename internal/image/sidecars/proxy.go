package sidecars

import (
	"github.com/dylanvgils/agentic-cli/internal/image/buildsteps"
	df "github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
	"github.com/dylanvgils/agentic-cli/internal/image/versions"
	"github.com/dylanvgils/agentic-cli/internal/infra/buildinfo"
)

const (
	// proxyPackagePath is the proxy's own entrypoint, so a release build skips the CLI's code.
	proxyPackagePath = ProxyModulePath + "/cmd/proxy"

	// proxyBuilderBinaryName is the binary's name in the builder stage.
	proxyBuilderBinaryName = "proxy"

	// proxyFinalBinaryName is the binary's name in the final image.
	proxyFinalBinaryName = "agentic-proxy"

	// proxyFinalImagePrefix is the distroless base; versions.json sets its Debian suffix.
	proxyFinalImagePrefix = "gcr.io/distroless/static-debian"
	proxyFinalTag         = "nonroot"

	// proxyBuilderBin is where the builder stage leaves the compiled binary.
	proxyBuilderBin = "/go/bin/" + proxyBuilderBinaryName

	// proxySourceDir is where local source is copied for dev builds.
	proxySourceDir = "/src"
)

// GenerateProxyDockerfile returns the proxy image's Dockerfile, from the published module or, for dev, local source.
func GenerateProxyDockerfile(version, registry string) string {
	return df.File{Stages: proxyStages(version, registry)}.Render()
}

// proxyStages builds the binary in a Go stage and runs it in a distroless one.
func proxyStages(version, registry string) []df.Stage {
	finalImage := buildsteps.PrefixImage(registry, proxyFinalImagePrefix+versions.Defaults().DistrolessDebian, proxyFinalTag)
	final := df.NewStage(df.From{Image: finalImage, As: "proxy"}).
		Add(df.Copy{
			From: "proxy-builder",
			Src:  proxyBuilderBin,
			Dest: "/usr/local/bin/" + proxyFinalBinaryName,
		}).
		Add(df.Entrypoint{Cmd: []string{proxyFinalBinaryName}}).
		Build()

	return []df.Stage{proxyBuilderStage(version, registry), final}
}

// proxyBuilderStage builds the binary: go install for a release, local source for dev.
func proxyBuilderStage(version, registry string) df.Stage {
	if buildinfo.IsDev(version) {
		return proxyDevBuilderStage(registry)
	}

	return proxyReleaseBuilderStage(version, registry)
}

// proxyBuilderBase is the Go builder setup both builder stages share.
func proxyBuilderBase(registry string) *df.StageBuilder {
	image := buildsteps.PrefixImage(registry, "golang", versions.Defaults().Go)
	return df.NewStage(df.From{Image: image, As: "proxy-builder"}).
		Add(df.Env{Key: "CGO_ENABLED", Value: "0"})
}

// proxyDevBuilderStage compiles the proxy binary from local source copied into the build context.
func proxyDevBuilderStage(registry string) df.Stage {
	return proxyBuilderBase(registry).
		Add(df.Copy{
			Src:  ".",
			Dest: proxySourceDir,
		}).
		Add(df.Workdir{Path: proxySourceDir}).
		Add(df.Run{Blocks: []df.Block{
			{Comment: "Compile the proxy binary from local source", Lines: []string{
				"go build -trimpath -o " + proxyBuilderBin + " ./cmd/proxy",
			}},
		}}).
		Build()
}

// proxyReleaseBuilderStage installs the proxy binary from the published module at the pinned version.
func proxyReleaseBuilderStage(version, registry string) df.Stage {
	return proxyBuilderBase(registry).
		Add(df.Arg{Key: "AGENTIC_VERSION", Default: version}).
		Add(df.Run{Blocks: []df.Block{
			{Comment: "Install the proxy binary at the pinned version", Lines: []string{
				"go install " + proxyPackagePath + "@${AGENTIC_VERSION}",
			}},
		}}).
		Build()
}
