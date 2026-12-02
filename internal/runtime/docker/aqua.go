package docker

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/infra/cleanup"
	"github.com/dylanvgils/agentic-cli/internal/infra/platform"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// aquaTokenEnv is the env var aqua reads a GitHub token from.
const aquaTokenEnv = "GITHUB_TOKEN"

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

// AquaUpdate bumps config's packages in a throwaway container and returns the new aqua.yaml and aqua's log; a non-empty
// token is its GITHUB_TOKEN.
func (c *Client) AquaUpdate(image, token, config string) (updated, log string, err error) {
	out, err := c.runAqua(image, token, config, tools.AquaUpdate)
	if err != nil {
		return "", "", err
	}
	return tools.ParseAquaUpdate(out)
}

// AquaList returns `aqua list` for config's registries, run in a throwaway container with token as GITHUB_TOKEN.
func (c *Client) AquaList(image, token, config string) (string, error) {
	return c.runAqua(image, token, config, tools.AquaRun, "list")
}

// AquaDescribe returns `aqua generate --detail` for packages: each one's latest version, description and link.
func (c *Client) AquaDescribe(image, token, config string, packages []string) (string, error) {
	args := append([]string{tools.AquaRun, "generate", "--detail"}, packages...)
	return c.runAqua(image, token, config, args...)
}

// runAqua runs command in a throwaway container, config on its stdin and a non-empty token as GITHUB_TOKEN, and returns
// its output.
func (c *Client) runAqua(image, token, config string, command ...string) (string, error) {
	var env []string
	if token != "" {
		env = []string{aquaTokenEnv + "=" + token}
	}

	runArgs := aquaRunArgs(image, platform.HostUser(), token != "", command...)
	out, err := c.runWithEnv(strings.NewReader(config), env, runArgs...)
	if err != nil {
		return "", fmt.Errorf("aqua failed; check that GitHub is reachable, or if rate-limited set GITHUB_TOKEN or run agentic secret set aqua: %w", err)
	}
	return out, nil
}

// aquaRunArgs returns the hardened `docker run` args for command, passing GITHUB_TOKEN on when withToken.
func aquaRunArgs(image string, user platform.User, withToken bool, command ...string) []string {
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
	if withToken {
		runArgs = append(runArgs, arg("env", aquaTokenEnv))
	}

	runArgs = append(runArgs, image)
	return append(runArgs, command...)
}
