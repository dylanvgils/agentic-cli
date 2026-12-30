package docker

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/image/buildsteps"
	"github.com/dylanvgils/agentic-cli/internal/image/layers"
	"github.com/dylanvgils/agentic-cli/internal/image/sidecars"
	"github.com/dylanvgils/agentic-cli/internal/image/toolimage"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/infra/buildinfo"
	"github.com/dylanvgils/agentic-cli/internal/infra/cleanup"
	"github.com/dylanvgils/agentic-cli/internal/infra/hostfs"
	"github.com/dylanvgils/agentic-cli/internal/infra/platform"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// BuildTool builds t's image and stamps its labels.
func (c *Client) BuildTool(t tools.Tool, image string, opts toolimage.BuildOptions) error {
	if err := c.prepareToolBuild(opts); err != nil {
		return err
	}

	if err := c.buildToolImage(t, image, opts); err != nil {
		return err
	}

	return c.stampImageLabels(image, t, opts)
}

// prepareToolBuild checks the apt packages and pulls the base image, if opts ask for it.
func (c *Client) prepareToolBuild(opts toolimage.BuildOptions) error {
	if opts.VerifyApt {
		if err := c.verifyAptPackages(opts); err != nil {
			return err
		}
	}

	if !opts.Pull && !opts.NoCache {
		return nil
	}

	base := buildsteps.DebianImageFor(opts.Registry, opts.Versions[layers.BaseName])
	return c.PullImage(base)
}

// buildToolImage generates t's Dockerfile and builds image from it.
func (c *Client) buildToolImage(t tools.Tool, image string, opts toolimage.BuildOptions) error {
	content, err := toolimage.GenerateDockerfile(t, c.layers, opts)
	if err != nil {
		return err
	}

	if err := c.buildFromContent(content, image, t, opts); err != nil {
		return fmt.Errorf("tool image: %w", err)
	}

	return nil
}

// BuildProxyImage generates the egress proxy Dockerfile and builds it: a released version
// installs the published module, a dev version compiles sourceDir (the agentic module root).
func (c *Client) BuildProxyImage(image, version, sourceDir string, opts sidecars.BuildOptions) (retErr error) {
	content := sidecars.GenerateProxyDockerfile(version, opts.Registry)

	tmpDir, err := writeTempDockerfile(content)
	if err != nil {
		return err
	}

	defer cleanup.Capture(&retErr, removeTempDir(tmpDir))

	// Released builds need only the generated Dockerfile in context; dev builds
	// compile the local tree, so the source root becomes the build context.
	context := tmpDir
	if buildinfo.IsDev(version) {
		if sourceDir == "" {
			return fmt.Errorf("proxy image: dev build requires the agentic source tree - run \"agentic build\" from the repository, or build a published version")
		}
		context = sourceDir
	}

	dockerfilePath := filepath.Join(tmpDir, "Dockerfile")
	args := globalImageBuildArgs(dockerfilePath, image, sidecars.ProxyImageSuffix, context, opts)
	if err := c.runProgress(args...); err != nil {
		return fmt.Errorf("proxy image: %w", err)
	}

	return nil
}

// BuildDindImage builds the Docker sidecar image, always pulling the upstream base for security patches.
func (c *Client) BuildDindImage(image string, opts sidecars.BuildOptions) (retErr error) {
	content := sidecars.GenerateDindDockerfile(opts.Registry)
	tmpDir, err := writeTempDockerfile(content)
	if err != nil {
		return err
	}

	defer cleanup.Capture(&retErr, removeTempDir(tmpDir))

	opts.Pull = true
	dockerfilePath := filepath.Join(tmpDir, "Dockerfile")
	args := globalImageBuildArgs(dockerfilePath, image, sidecars.DindImageSuffix, tmpDir, opts)
	if err := c.runProgress(args...); err != nil {
		return fmt.Errorf("docker sidecar image: %w", err)
	}

	return nil
}

// BuildDockerdImage builds image, which adds dockerd to the local tool image parent; it never pulls, since the parent only
// exists locally.
func (c *Client) BuildDockerdImage(image string, parent *ImageInfo) (retErr error) {
	content := toolimage.GenerateDockerdDockerfile(parent.Image, parent.User)
	tmpDir, err := writeTempDockerfile(content)
	if err != nil {
		return err
	}

	defer cleanup.Capture(&retErr, removeTempDir(tmpDir))

	args := dockerdImageBuildArgs(tmpDir, image, parent)
	if err := c.runProgress(args...); err != nil {
		return fmt.Errorf("dockerd image: %w", err)
	}
	return nil
}

// dockerdImageBuildArgs computes the docker build args for the dockerd image derived from parent.
func dockerdImageBuildArgs(tmpDir, image string, parent *ImageInfo) []string {
	return []string{
		"build",
		label(sandbox.LabelProject, sandbox.LabelProjectVal),
		label(labelBuilt, buildBuiltLabel()),
		label(labelCLIVersion, buildinfo.Version),
		label(labelTool, toolimage.DockerdImageSuffix),
		label(labelDockerdParent, parent.FullID),
		arg("tag", image),
		arg("file", filepath.Join(tmpDir, "Dockerfile")),
		tmpDir,
	}
}

// globalImageBuildArgs returns the build args for a global (non-namespaced) image.
func globalImageBuildArgs(dockerfilePath, image, toolLabel, context string, opts sidecars.BuildOptions) []string {
	args := []string{
		"build",
		label(sandbox.LabelProject, sandbox.LabelProjectVal),
		label(labelBuilt, buildBuiltLabel()),
		label(labelCLIVersion, buildinfo.Version),
		label(labelTool, toolLabel),
	}

	if opts.NoCache {
		args = append(args, arg("no-cache"))
	}

	if opts.NoCache || opts.Pull {
		args = append(args, arg("pull"))
	}

	args = append(args,
		arg("tag", image),
		arg("file", dockerfilePath),
		context)

	return args
}

// buildFromContent writes content to a temp Dockerfile and builds the image.
func (c *Client) buildFromContent(content, image string, t tools.Tool, opts toolimage.BuildOptions) (retErr error) {
	tmpDir, err := writeTempDockerfile(content)
	if err != nil {
		return err
	}

	defer cleanup.Capture(&retErr, removeTempDir(tmpDir))

	return c.buildImage(tmpDir, image, t, opts)
}

// writeTempDockerfile writes content as a Dockerfile in a fresh temp dir, returned as the build context.
func writeTempDockerfile(content string) (tmpDir string, err error) {
	tmpDir, err = os.MkdirTemp("", "agentic-build-*")
	if err != nil {
		return "", fmt.Errorf("temp dir: %w", err)
	}

	dockerfilePath := filepath.Join(tmpDir, "Dockerfile")
	if err = hostfs.Private.WriteFile(dockerfilePath, []byte(content)); err != nil {
		_ = os.RemoveAll(tmpDir)
		return "", fmt.Errorf("write Dockerfile: %w", err)
	}

	return tmpDir, nil
}

// removeTempDir returns a cleanup func that removes a dir from writeTempDockerfile.
func removeTempDir(tmpDir string) func() error {
	return func() error {
		if err := os.RemoveAll(tmpDir); err != nil {
			return fmt.Errorf("remove temp dir: %w", err)
		}
		return nil
	}
}

// buildImage runs docker build for the tool image.
func (c *Client) buildImage(tmpDir, image string, t tools.Tool, opts toolimage.BuildOptions) error {
	args := c.buildImageArgs(tmpDir, image, t, opts)
	return c.runProgress(args...)
}

// buildImageArgs computes the docker build args for the tool image.
func (c *Client) buildImageArgs(tmpDir, image string, t tools.Tool, opts toolimage.BuildOptions) []string {
	dockerfilePath := filepath.Join(tmpDir, "Dockerfile")
	namespace := strings.TrimSuffix(image, "-"+t.Name)

	args := []string{
		"build",
		label(sandbox.LabelProject, sandbox.LabelProjectVal),
		label(labelBuilt, buildBuiltLabel()),
		label(labelCLIVersion, buildinfo.Version),
		label(labelNamespace, namespace),
		label(labelTool, t.Name),
	}

	if opts.NoCache {
		args = append(args, arg("no-cache"))
	}

	if opts.CacheBust != "" {
		args = append(args, buildArg("CACHEBUST", opts.CacheBust))
	}

	if opts.AptRefresh != "" {
		args = append(args, buildArg("APT_REFRESH", opts.AptRefresh))
	}

	if opts.NoCache || opts.Pull {
		args = append(args, arg("pull"), label(labelPulled, newPulled()))
	} else if opts.Pulled != "" {
		args = append(args, label(labelPulled, opts.Pulled))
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

	extras := opts.Extras(t, c.layers)
	for _, name := range layers.BuildLayers(extras) {
		if ver := opts.Versions[name]; ver != "" {
			key := strings.ToUpper(name) + "_VERSION"
			args = append(args, buildArg(key, ver))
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
