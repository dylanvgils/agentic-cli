package docker

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/infra/buildinfo"
	"github.com/dylanvgils/agentic-cli/internal/infra/cleanup"
	"github.com/dylanvgils/agentic-cli/internal/infra/hostfs"
	"github.com/dylanvgils/agentic-cli/internal/infra/platform"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// BuildTool generates a multi-stage Dockerfile for the named tool, builds it, and stamps labels with the detected tool version.
func (c *Client) BuildTool(tool, image string, opts tools.BuildOptions) error {
	if opts.VerifyApt {
		if err := c.verifyAptPackages(opts.AptPackages, opts.Registry); err != nil {
			return err
		}
	}

	content, err := tools.GenerateDockerfile(tool, opts)
	if err != nil {
		return err
	}

	err = withTempDockerfile(content, func(dir string) error {
		return c.runProgress(buildImageArgs(dir, image, tool, opts)...)
	})
	if err != nil {
		return fmt.Errorf("tool image: %w", err)
	}

	c.stampImageLabels(image, tool, opts)

	return nil
}

// BuildProxyImage generates the egress proxy Dockerfile and builds it: a released version
// installs the published module, a dev version compiles sourceDir (the agentic module root).
func (c *Client) BuildProxyImage(image, version, sourceDir string, opts tools.BuildOptions) error {
	// Released builds need only the generated Dockerfile in context; dev builds
	// compile the local tree, so the source root becomes the build context.
	dev := buildinfo.IsDev(version)
	if dev && sourceDir == "" {
		return fmt.Errorf("proxy image: dev build requires the agentic source tree - run \"agentic build\" from the repository, or build a published version")
	}

	err := withTempDockerfile(tools.GenerateProxyDockerfile(version, opts.Registry), func(dir string) error {
		context := dir
		if dev {
			context = sourceDir
		}
		return c.runProgress(globalImageBuildArgs(dir, image, tools.ProxyImageSuffix, context, opts)...)
	})
	if err != nil {
		return fmt.Errorf("proxy image: %w", err)
	}
	return nil
}

// BuildDindImage builds the Docker sidecar image, always pulling the upstream base for security patches.
func (c *Client) BuildDindImage(image string, opts tools.BuildOptions) error {
	opts.Pull = true
	err := withTempDockerfile(tools.GenerateDindDockerfile(opts.Registry), func(dir string) error {
		return c.runProgress(globalImageBuildArgs(dir, image, tools.DindImageSuffix, dir, opts)...)
	})
	if err != nil {
		return fmt.Errorf("docker sidecar image: %w", err)
	}
	return nil
}

// BuildDockerdImage builds image, which adds dockerd to the local tool image parent; it never pulls, since the parent only
// exists locally.
func (c *Client) BuildDockerdImage(image string, parent *ImageInfo) error {
	err := withTempDockerfile(tools.GenerateDockerdDockerfile(parent.Image, parent.User), func(dir string) error {
		return c.runProgress(dockerdImageBuildArgs(dir, image, parent)...)
	})
	if err != nil {
		return fmt.Errorf("dockerd image: %w", err)
	}
	return nil
}

// dockerdImageBuildArgs computes the docker build args for the dockerd image derived from parent.
func dockerdImageBuildArgs(tmpDir, image string, parent *ImageInfo) []string {
	args := []string{"build"}
	args = append(args, imageLabels(tools.DockerdImageSuffix)...)
	return append(args,
		label(labelDockerdParent, parent.FullID),
		arg("tag", image),
		arg("file", filepath.Join(tmpDir, "Dockerfile")),
		tmpDir,
	)
}

// globalImageBuildArgs returns the build args for a global (non-namespaced) image, its Dockerfile in dir.
func globalImageBuildArgs(dir, image, toolLabel, context string, opts tools.BuildOptions) []string {
	args := []string{"build"}
	args = append(args, imageLabels(toolLabel)...)

	if opts.NoCache {
		args = append(args, arg("no-cache"))
	}

	if opts.NoCache || opts.Pull {
		args = append(args, arg("pull"))
	}

	args = append(args,
		arg("tag", image),
		arg("file", filepath.Join(dir, "Dockerfile")),
		context)

	return args
}

// withTempDockerfile writes content as a Dockerfile in a fresh temp dir and runs build with it, removing the dir after.
func withTempDockerfile(content string, build func(dir string) error) (retErr error) {
	dir, err := os.MkdirTemp("", "agentic-build-*")
	if err != nil {
		return fmt.Errorf("temp dir: %w", err)
	}
	defer cleanup.Capture(&retErr, func() error {
		if err := os.RemoveAll(dir); err != nil {
			return fmt.Errorf("remove temp dir: %w", err)
		}
		return nil
	})

	if err := hostfs.Private.WriteFile(filepath.Join(dir, "Dockerfile"), []byte(content)); err != nil {
		return fmt.Errorf("write Dockerfile: %w", err)
	}
	return build(dir)
}

// buildImageArgs computes the docker build args for the tool image.
func buildImageArgs(tmpDir, image, tool string, opts tools.BuildOptions) []string {
	dockerfilePath := filepath.Join(tmpDir, "Dockerfile")
	namespace := strings.TrimSuffix(image, "-"+tool)

	args := []string{"build"}
	args = append(args, imageLabels(tool)...)
	args = append(args, label(labelNamespace, namespace))

	if opts.NoCache {
		args = append(args, arg("no-cache"))
	} else if opts.CacheBust != "" {
		args = append(args, buildArg("CACHEBUST", opts.CacheBust))
	}

	if opts.NoCache || opts.Pull {
		args = append(args, arg("pull"), label(labelPulled, nowLabel()))
	}

	if opts.SkipInstallChecksum {
		args = append(args, buildArg("SKIP_INSTALL_CHECKSUM", "true"))
	}

	args = append(args, sandbox.RepeatArg("cache-from", opts.CacheFrom)...)
	args = append(args, sandbox.RepeatArg("cache-to", opts.CacheTo)...)

	host := platform.HostUser()
	args = append(
		args,
		buildArg("HOST_UID", strconv.Itoa(host.UID)),
		buildArg("HOST_GID", strconv.Itoa(host.GID)),
	)

	for _, name := range tools.BuildLayers(opts.BaseOverride) {
		if ver := opts.Versions[name]; ver != "" {
			args = append(args, buildArg(strings.ToUpper(name)+"_VERSION", ver))
		}
	}

	args = append(args,
		arg("tag", image),
		arg("file", dockerfilePath),
		tmpDir)

	return args
}

// buildArg returns a --build-arg flag setting name to value.
func buildArg(name, value string) string {
	return arg("build-arg", name+"="+value)
}

// imageLabels returns the labels every image agentic builds gets, tool's included.
func imageLabels(tool string) []string {
	return []string{
		label(sandbox.LabelProject, sandbox.LabelProjectVal),
		label(labelBuilt, nowLabel()),
		label(labelCLIVersion, buildinfo.Version),
		label(labelTool, tool),
	}
}
