package docker

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/infra/cleanup"
	"github.com/dylanvgils/agentic-cli/internal/infra/platform"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// BuildAquaImage builds the aqua helper image, with its log only in the error.
func (c *Client) BuildAquaImage(image string, opts tools.BuildOptions) (retErr error) {
	tmpDir, err := writeTempDockerfile(tools.GenerateAquaDockerfile(opts.Registry))
	if err != nil {
		return err
	}

	defer cleanup.Capture(&retErr, removeTempDir(tmpDir))

	dockerfilePath := filepath.Join(tmpDir, "Dockerfile")
	if _, err := c.run(globalImageBuildArgs(dockerfilePath, image, tools.AquaImageSuffix, tmpDir, opts)...); err != nil {
		return fmt.Errorf("aqua image (downloads aqua from GitHub; check that it is reachable): %w", err)
	}

	return nil
}

// AquaUpdate bumps config's packages in a throwaway container and returns the new aqua.yaml and aqua's log.
func (c *Client) AquaUpdate(image, config string) (updated, log string, err error) {
	out, err := c.runAqua(image, config, tools.AquaUpdate)
	if err != nil {
		return "", "", err
	}
	return tools.ParseAquaUpdate(out)
}

// AquaList returns `aqua list` for config's registries, run in a throwaway container.
func (c *Client) AquaList(image, config string) (string, error) {
	return c.runAqua(image, config, tools.AquaRun, "list")
}

// AquaDescribe returns `aqua generate --detail` for packages: each one's latest version, description and link.
func (c *Client) AquaDescribe(image, config string, packages []string) (string, error) {
	args := append([]string{tools.AquaRun, "generate", "--detail"}, packages...)
	return c.runAqua(image, config, args...)
}

// runAqua runs command in a throwaway container, config on its stdin, and returns its output.
func (c *Client) runAqua(image, config string, command ...string) (string, error) {
	runArgs := aquaRunArgs(image, platform.HostUser(), command...)
	out, err := c.runWithStdin(strings.NewReader(config), runArgs...)
	if err != nil {
		return "", fmt.Errorf("aqua failed; check that GitHub is reachable, or set GITHUB_TOKEN if rate-limited: %w", err)
	}
	return out, nil
}

// aquaRunArgs returns the hardened `docker run` args for command.
func aquaRunArgs(image string, user platform.User, command ...string) []string {
	limits := sandbox.DefaultLimits
	runArgs := []string{
		"run",
		rmFlag,
		"--interactive",
		readOnlyFlag,
		label(sandbox.LabelProject, sandbox.LabelProjectVal),
		arg("pids-limit", limits.PidsLimit),
		arg("cpus", limits.CPUs),
		arg("memory", limits.Memory),
		arg("cap-drop", "ALL"),
		arg("security-opt", "no-new-privileges:true"),
		arg("user", user.String()),
		arg("tmpfs", sandbox.TmpfsMount(tools.AquaWorkDir, sandbox.TmpfsOptions{Mode: "1777"})),
	}

	// Name only, so the token stays out of the args and the command log
	if os.Getenv("GITHUB_TOKEN") != "" {
		runArgs = append(runArgs, arg("env", "GITHUB_TOKEN"))
	}

	runArgs = append(runArgs, image)
	return append(runArgs, command...)
}
