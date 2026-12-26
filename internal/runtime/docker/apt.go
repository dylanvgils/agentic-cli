package docker

import (
	"fmt"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/image/buildsteps"
	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
	"github.com/dylanvgils/agentic-cli/internal/infra/platform"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// aptCheckScript prints the packages apt doesn't know, without apt's user switch.
const aptCheckScript = `apt-get -o APT::Sandbox::User=root update -qq >/dev/null 2>&1
for pkg in "$@"; do
  apt-cache show "$pkg" >/dev/null 2>&1 || echo "$pkg"
done`

// aptWriteDirs are the dirs apt writes its index and temp files to.
var aptWriteDirs = []string{
	"/tmp",
	"/var/cache/apt",
	"/var/lib/apt/lists",
}

// verifyAptPackages checks that all named packages exist in the debian apt index before the
// Docker build starts, so a missing package fails fast with a clear error.
func (c *Client) verifyAptPackages(packages []string, registry string) error {
	if len(packages) == 0 {
		return nil
	}

	logging.Detail("verifying apt packages...")

	debianImage := buildsteps.DebianImageFor(registry)
	if err := c.runProgress("pull", debianImage); err != nil {
		return fmt.Errorf("failed to pull verification image: %w", err)
	}

	missing, err := c.missingAptPackages(packages, debianImage)
	if err != nil {
		return err
	}

	if len(missing) > 0 {
		return fmt.Errorf("apt packages not found: %s", strings.Join(missing, ", "))
	}

	return nil
}

// missingAptPackages returns names from packages absent from the debian apt index; image must already be pulled.
func (c *Client) missingAptPackages(packages []string, image string) ([]string, error) {
	args := aptCheckArgs(packages, image)
	out, err := c.run(args...)
	if err != nil {
		return nil, fmt.Errorf("apt package verification failed: %w", err)
	}

	var missing []string
	for line := range strings.SplitSeq(strings.TrimSpace(out), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			missing = append(missing, line)
		}
	}

	return missing, nil
}

// aptCheckArgs returns the `docker run` args that check packages in image as the host user.
func aptCheckArgs(packages []string, image string) []string {
	user := platform.HostUser()
	args := hardenedRunArgs(user)
	for _, dir := range aptWriteDirs {
		mount := sandbox.TmpfsMount(dir, sandbox.TmpfsOptions{Mode: "1777"})
		args = append(args, arg("tmpfs", mount))
	}

	args = append(args, image, "sh", "-c", aptCheckScript, "--")
	return append(args, packages...)
}
