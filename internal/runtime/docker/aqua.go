package docker

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/infra/cleanup"
	"github.com/dylanvgils/agentic-cli/internal/infra/platform"
	"github.com/dylanvgils/agentic-cli/internal/infra/redact"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// BuildAquaImage builds the aqua helper image, with its log only in the error.
func (c *Client) BuildAquaImage(opts tools.BuildOptions) (retErr error) {
	tmpDir, err := writeTempDockerfile(tools.GenerateAquaDockerfile(opts.Registry))
	if err != nil {
		return err
	}

	defer cleanup.Capture(&retErr, removeTempDir(tmpDir))

	dockerfilePath := filepath.Join(tmpDir, "Dockerfile")
	if _, err := c.run(globalImageBuildArgs(dockerfilePath, tools.AquaImage, tools.AquaImageSuffix, tmpDir, opts)...); err != nil {
		return fmt.Errorf("aqua image (downloads aqua from GitHub; check that it is reachable): %w", err)
	}

	return nil
}

// AquaUpdate bumps config's packages in a throwaway container and returns the new aqua.yaml and aqua's log.
func (c *Client) AquaUpdate(token redact.String, config string) (updated, log string, err error) {
	out, err := c.runAqua(token, config, tools.AquaUpdate)
	if err != nil {
		return "", "", err
	}
	return tools.ParseAquaUpdate(out)
}

// AquaList returns `aqua list` for config's registries, run in a throwaway container.
func (c *Client) AquaList(token redact.String, config string) (string, error) {
	return c.runAqua(token, config, tools.AquaRun, "list")
}

// AquaDescribe returns `aqua generate --detail` for packages: each one's latest version, description and link.
func (c *Client) AquaDescribe(token redact.String, config string, packages []string) (string, error) {
	args := append([]string{tools.AquaRun, "generate", "--detail"}, packages...)
	return c.runAqua(token, config, args...)
}

// runAqua runs command in a throwaway container with token and config on stdin and returns its output; token is optional.
func (c *Client) runAqua(token redact.String, config string, command ...string) (string, error) {
	plain := token.Reveal()
	if strings.ContainsAny(plain, "\r\n") {
		return "", errors.New("aqua: the GitHub token must be a single line")
	}

	stdin := fmt.Sprintf(tools.AquaStdinFormat, plain, config)
	runArgs := aquaRunArgs(platform.HostUser(), command...)
	out, err := c.runWithStdin(strings.NewReader(stdin), runArgs...)
	if err != nil {
		return "", fmt.Errorf("aqua failed; check that GitHub is reachable, or store a token with agentic secret set aqua: %w", err)
	}
	return out, nil
}

// aquaRunArgs returns the hardened `docker run` args for command.
func aquaRunArgs(user platform.User, command ...string) []string {
	tmpfs := sandbox.TmpfsMount(tools.AquaWorkDir, sandbox.TmpfsOptions{Mode: "1777"})
	runArgs := hardenedRunArgs(user)
	runArgs = append(runArgs,
		"--interactive",
		arg("tmpfs", tmpfs),
		tools.AquaImage,
	)
	return append(runArgs, command...)
}
