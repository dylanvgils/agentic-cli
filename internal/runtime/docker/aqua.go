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
func (c *Client) AquaUpdate(image, token, config string) (updated, log string, err error) {
	out, err := c.runAqua(image, token, config, tools.AquaUpdate)
	if err != nil {
		return "", "", err
	}
	return tools.ParseAquaUpdate(out)
}

// AquaList returns `aqua list` for config's registries, run in a throwaway container.
func (c *Client) AquaList(image, token, config string) (string, error) {
	return c.runAqua(image, token, config, tools.AquaRun, "list")
}

// AquaDescribe returns `aqua generate --detail` for packages: each one's latest version, description and link.
func (c *Client) AquaDescribe(image, token, config string, packages []string) (string, error) {
	args := append([]string{tools.AquaRun, "generate", "--detail"}, packages...)
	return c.runAqua(image, token, config, args...)
}

// runAqua runs command in a throwaway container with config on stdin and returns its output; token is optional.
func (c *Client) runAqua(image, token, config string, command ...string) (string, error) {
	env := aquaEnv(token)
	runArgs := aquaRunArgs(image, platform.HostUser(), env, command...)
	out, err := c.runWithEnv(strings.NewReader(config), env, runArgs...)
	if err != nil {
		return "", fmt.Errorf("aqua failed; check that GitHub is reachable, or store a token with agentic secret set aqua: %w", err)
	}
	return out, nil
}

// aquaEnv returns the env that hands token to aqua, none without one.
func aquaEnv(token string) []string {
	if token == "" {
		return nil
	}
	return []string{tools.AquaTokenEnv + "=" + token}
}

// aquaRunArgs returns the hardened `docker run` args for command, passing env on by name.
func aquaRunArgs(image string, user platform.User, env []string, command ...string) []string {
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
	runArgs = append(runArgs, envNameArgs(env)...)
	runArgs = append(runArgs, image)
	return append(runArgs, command...)
}

// envNameArgs returns an --env flag naming each env entry's key, so values stay out of the args and the command log.
func envNameArgs(env []string) []string {
	args := make([]string, len(env))
	for i, entry := range env {
		name, _, _ := strings.Cut(entry, "=")
		args[i] = arg("env", name)
	}
	return args
}
