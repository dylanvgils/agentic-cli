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

// aquaUpdateScript bumps the packages of the aqua.yaml on stdin and prints it, then aqua's log.
const aquaUpdateScript = `set -eu
cat > aqua.yaml
if ! aqua update --only-package > update.log 2>&1; then
  cat update.log
  exit 1
fi
cat aqua.yaml
echo "` + aquaLogMarker + `"
cat update.log`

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

// aquaUpdateArgs returns the hardened `docker run` args for AquaUpdate.
func aquaUpdateArgs(image string, user platform.User) []string {
	limits := sandbox.DefaultLimits
	args := []string{
		"run", rmFlag, "--interactive", readOnlyFlag,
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
		args = append(args, arg("env", "GITHUB_TOKEN"))
	}

	return append(args, image, "sh", "-c", aquaUpdateScript)
}
