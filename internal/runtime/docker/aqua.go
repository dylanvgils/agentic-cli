package docker

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/image/sidecars"
	"github.com/dylanvgils/agentic-cli/internal/image/toolimage"
	"github.com/dylanvgils/agentic-cli/internal/infra/cleanup"
	"github.com/dylanvgils/agentic-cli/internal/infra/platform"
	"github.com/dylanvgils/agentic-cli/internal/infra/redact"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// BuildAquaImage builds the aqua helper image, with its log only in the error.
func (c *Client) BuildAquaImage(opts toolimage.BuildOptions) (retErr error) {
	content := sidecars.GenerateAquaDockerfile(opts.Registry)
	tmpDir, err := writeTempDockerfile(content)
	if err != nil {
		return err
	}

	defer cleanup.Capture(&retErr, removeTempDir(tmpDir))

	dockerfilePath := filepath.Join(tmpDir, "Dockerfile")
	args := globalImageBuildArgs(dockerfilePath, sidecars.AquaImage, sidecars.AquaImageSuffix, tmpDir, opts)
	if _, err := c.run(args...); err != nil {
		return fmt.Errorf("aqua image (downloads aqua from GitHub; check that it is reachable): %w", err)
	}

	return nil
}

// RunAqua runs command in a throwaway container with token and config on stdin and returns its output; token is optional.
func (c *Client) RunAqua(token redact.String, config string, command ...string) (string, error) {
	plain := token.Reveal()
	if strings.ContainsAny(plain, "\r\n") {
		return "", errors.New("aqua: the GitHub token must be a single line")
	}

	stdin := fmt.Sprintf(sidecars.AquaStdinFormat, plain, config)
	runArgs := aquaRunArgs(platform.HostUser(), command...)
	out, err := c.runWithStdin(strings.NewReader(stdin), runArgs...)
	if err != nil {
		return "", fmt.Errorf("aqua failed; check that GitHub is reachable, or store a token with agentic secret set github-public: %w", err)
	}
	return out, nil
}

// aquaRunArgs returns the hardened `docker run` args for command.
func aquaRunArgs(user platform.User, command ...string) []string {
	tmpfs := sandbox.TmpfsMount(sidecars.AquaWorkDir, sandbox.TmpfsOptions{Mode: "1777"})
	runArgs := hardenedRunArgs(user)
	runArgs = append(runArgs,
		"--interactive",
		arg("tmpfs", tmpfs),
		sidecars.AquaImage,
	)
	return append(runArgs, command...)
}
