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

// aquaLogMarker separates the updated aqua.yaml from aqua's log in aquaUpdateScript's output.
const aquaLogMarker = "--- agentic: aqua log ---"

// aquaUpdateScript reads aqua.yaml from stdin, bumps its packages (not the registry) and prints it, then aqua's log.
const aquaUpdateScript = `set -eu
cat > aqua.yaml
if ! aqua update --only-package > update.log 2>&1; then
  cat update.log
  exit 1
fi
cat aqua.yaml
echo "` + aquaLogMarker + `"
cat update.log`

// BuildAquaImage builds the aqua helper image quietly, its log only in the error; a cached build is cheap, and a pinned
// aqua bump changes its args.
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

// AquaUpdate runs `aqua update --only-package` on config in a throwaway container of image and returns the updated
// aqua.yaml and aqua's log, which has warnings such as a package it couldn't look up.
func (c *Client) AquaUpdate(image, config string) (updated, log string, err error) {
	out, err := c.runWithStdin(strings.NewReader(config), aquaUpdateArgs(image, platform.HostUser())...)
	if err != nil {
		return "", "", fmt.Errorf("aqua update failed; check that GitHub is reachable, or set GITHUB_TOKEN if rate-limited: %w", err)
	}

	updated, log, ok := strings.Cut(out, aquaLogMarker+"\n")
	if !ok {
		return "", "", fmt.Errorf("aqua update: unexpected output: %s", out)
	}
	return updated, log, nil
}

// aquaUpdateArgs returns the hardened `docker run` args for AquaUpdate: read-only, no capabilities, writes only to a tmpfs.
func aquaUpdateArgs(image string, user platform.User) []string {
	limits := sandbox.DefaultLimits
	args := []string{
		"run", "--rm", "--interactive", "--read-only",
		label(sandbox.LabelProject, sandbox.LabelProjectVal),
		arg("pids-limit", limits.PidsLimit),
		arg("cpus", limits.CPUs),
		arg("memory", limits.Memory),
		arg("cap-drop", "ALL"),
		arg("security-opt", "no-new-privileges:true"),
		arg("user", user.String()),
		arg("tmpfs", sandbox.TmpfsMount(tools.AquaWorkDir, sandbox.TmpfsOptions{})),
	}

	// Name only, so the token stays out of the args and the command log
	if os.Getenv("GITHUB_TOKEN") != "" {
		args = append(args, arg("env", "GITHUB_TOKEN"))
	}

	return append(args, image, "sh", "-c", aquaUpdateScript)
}
