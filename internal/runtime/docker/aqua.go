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

// aquaOutputScript runs aqua with its args on the aqua.yaml on stdin and prints the output, aqua's log only on failure.
const aquaOutputScript = `set -eu
cat > aqua.yaml
if ! aqua "$@" > out.txt 2> aqua.log; then
  cat aqua.log
  exit 1
fi
cat out.txt`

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
	out, err := c.runAqua(image, config, aquaUpdateScript)
	if err != nil {
		return "", "", err
	}

	updated, log, ok := strings.Cut(out, aquaLogMarker+"\n")
	if !ok {
		return "", "", fmt.Errorf("aqua update: unexpected output: %s", out)
	}
	return updated, log, nil
}

// AquaList returns `aqua list` for config's registries, run in a throwaway container.
func (c *Client) AquaList(image, config string) (string, error) {
	return c.runAqua(image, config, aquaOutputScript, "list")
}

// AquaDescribe returns `aqua generate --detail` for packages: each one's latest version, description and link.
func (c *Client) AquaDescribe(image, config string, packages []string) (string, error) {
	args := append([]string{"generate", "--detail"}, packages...)
	return c.runAqua(image, config, aquaOutputScript, args...)
}

// runAqua runs script with args in a throwaway container, config on its stdin, and returns its output.
func (c *Client) runAqua(image, config, script string, args ...string) (string, error) {
	runArgs := aquaRunArgs(image, platform.HostUser(), script, args...)
	out, err := c.runWithStdin(strings.NewReader(config), runArgs...)
	if err != nil {
		return "", fmt.Errorf("aqua failed; check that GitHub is reachable, or set GITHUB_TOKEN if rate-limited: %w", err)
	}
	return out, nil
}

// aquaRunArgs returns the hardened `docker run` args for script with args.
func aquaRunArgs(image string, user platform.User, script string, args ...string) []string {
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

	// aqua is the script's $0, so args are its "$@"
	runArgs = append(runArgs,
		image,
		"sh",
		"-c",
		script,
		"aqua",
	)
	return append(runArgs, args...)
}
