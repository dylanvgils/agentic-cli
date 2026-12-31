//go:build integration

package dind

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/dylanvgils/agentic-cli/test/integration/platform"
	"github.com/stretchr/testify/require"
)

const (
	registryHost     = "registry.example.test"
	registryUser     = "robot$agentic"
	registryPassword = "test-secret-value"

	privateImage = registryHost + "/project/app:latest"
)

// dockerWrapper makes the egress proxy trust a CA: %[1]s is the CA, %[2]s the real docker.
const dockerWrapper = `#!/bin/sh
case "$*" in
*--name=agentic-proxy-*)
  for arg do
    shift
    set -- "$@" "$arg"
    if [ "$arg" = create ]; then
      set -- "$@" --env=SSL_CERT_FILE=/registry-ca.pem '--volume=%[1]s:/registry-ca.pem:ro'
    fi
  done
  ;;
esac
exec '%[2]s' "$@"
`

// startRegistry starts the private registry on agentic-net, the proxy's egress network.
func startRegistry(t *testing.T) *platform.FakeResource {
	t.Helper()
	return platform.FakeContainer(t).
		OnNetwork("agentic-net").
		WithAlias(registryHost).
		WithEnv("REGISTRY_HOST", registryHost).
		WithEnv("REGISTRY_USER", registryUser).
		WithEnv("REGISTRY_PASSWORD", registryPassword).
		ServingRegistry().
		Create()
}

// dindRun starts building a --dind run whose proxy trusts registry's CA.
func dindRun(t *testing.T, registry *platform.FakeResource) *platform.ToolRun {
	t.Helper()
	docker, err := exec.LookPath("docker")
	require.NoError(t, err)

	dir := platform.TempDirIn(t, platform.RootDir())
	script := fmt.Sprintf(dockerWrapper, registry.UpstreamCA(), docker)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "docker"), []byte(script), 0o755))

	return platform.NewToolRun(t).
		WithDind().
		WithPathDir(dir)
}

// passwordFile returns a file with the registry password, outside the work dir.
func passwordFile(t *testing.T) string {
	t.Helper()
	path := filepath.Join(platform.TempDirIn(t, platform.RootDir()), "password")
	require.NoError(t, os.WriteFile(path, []byte(registryPassword+"\n"), 0o600))

	return path
}

// pullScript pulls the private image and prints pull=ok|failed.
func pullScript() string {
	return "docker pull " + privateImage + " 2>&1 && echo pull=ok || echo pull=failed\n"
}

// pushScript pushes the pulled image under a new tag and prints push=ok|failed.
func pushScript() string {
	pushed := registryHost + "/project/app:pushed"
	return "docker tag " + privateImage + " " + pushed + "\n" +
		"docker push " + pushed + " 2>&1 && echo push=ok || echo push=failed\n"
}

// buildScript builds on the private image and prints build=ok|failed.
func buildScript() string {
	return "printf 'FROM " + privateImage + "\\nCOPY private.txt /copy.txt\\n' > /tmp/Dockerfile\n" +
		"echo copied > /tmp/private.txt\n" +
		"docker build --no-cache --pull --file /tmp/Dockerfile /tmp 2>&1 && echo build=ok || echo build=failed\n"
}

// loginScript prints the decoded login, and leak=yes if the sandbox has the password.
func loginScript() string {
	auth := `.auths["` + registryHost + `"].auth`
	return `echo "login=$(jq -r '` + auth + `' "$DOCKER_CONFIG/config.json" | base64 -d)"` + "\n" +
		`{ env; cat "$DOCKER_CONFIG/config.json"; jq -r '` + auth + ` | @base64d' "$DOCKER_CONFIG/config.json"; } | ` +
		`grep -q '` + registryPassword + `' && echo leak=yes || echo leak=no` + "\n"
}

// containersScript runs count containers of an image it builds from /bin/true.
func containersScript(count int) string {
	return "set -e\n" +
		"mkdir -p /tmp/true/root\n" +
		"cp --dereference --parents /bin/true $(ldd /bin/true | grep -o '/[^ ]*') /tmp/true/root\n" +
		"printf 'FROM scratch\\nCOPY root /\\n' > /tmp/true/Dockerfile\n" +
		"docker build --tag true /tmp/true\n" +
		fmt.Sprintf("for i in $(seq %d); do docker run --rm --network=none true /bin/true; done\n", count)
}

// sidecarOf returns the name of a started run's Docker sidecar.
func sidecarOf(t *testing.T, tool *platform.ToolRun) string {
	t.Helper()
	names := tool.Containers()
	i := slices.IndexFunc(names, func(name string) bool { return strings.HasPrefix(name, "agentic-docker-") })
	require.GreaterOrEqual(t, i, 0, "run has no docker sidecar: %v", names)

	return names[i]
}

// zombies returns the exited processes in container that nothing reaped.
func zombies(t *testing.T, container string) []string {
	t.Helper()
	processes := platform.Docker(t, "exec", container, "ps", "-o", "stat,comm")

	var result []string
	for line := range strings.Lines(processes) {
		if strings.HasPrefix(line, "Z") {
			result = append(result, strings.TrimSpace(line))
		}
	}

	return result
}
