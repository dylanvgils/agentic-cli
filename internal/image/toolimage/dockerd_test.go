package toolimage

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestDockerdImage(t *testing.T) {
	// Act
	result := DockerdImage("agentic-claude")

	// Assert
	assert.Equal(t, "agentic-claude-dockerd", result)
}

func TestGenerateDockerdDockerfile(t *testing.T) {
	// Act
	result := GenerateDockerdDockerfile("agentic-claude", "copilot")

	// Assert - builds on the parent as root, with the daemon pinned to the CLI release
	assert.Contains(t, result, "FROM agentic-claude AS dockerd")
	assert.Contains(t, result, "USER root")
	assert.Contains(t, result, `"docker-ce=$(dpkg-query --show --showformat='${Version}' docker-ce-cli)"`)
	assert.Contains(t, result, "containerd.io")
	assert.Contains(t, result, "iptables")
	assert.Contains(t, result, "busybox")
	assert.NotContains(t, result, "docker-ce-cli=")

	// Assert - the tool user's primary group gets the socket
	assert.Contains(t, result, `printf '{"group": "%s"}\n' "$(id -g copilot)" > /etc/docker/daemon.json`)
	assert.NotContains(t, result, "HOST_GID")

	// Assert - the init runs dockerd, stops it on any shutdown signal and then powers off
	assert.Contains(t, result, "COPY --chmod=0755 <<'EOF' "+DockerdInit)
	assert.Contains(t, result, "dockerd &\n")
	assert.Contains(t, result, `trap 'kill "$pid"' TERM INT PWR $(seq 34 64)`+"\n")
	assert.Contains(t, result, "exec busybox poweroff -f\n")

	// Assert - the entrypoint gives inner containers the proxy at the host alias IP, then runs the tool's
	assert.Contains(t, result, "COPY --chmod=0755 <<'EOF' "+dockerdEntrypoint)
	assert.Contains(t, result, "host_alias="+MicrosandboxHostAlias+"\n")
	assert.Contains(t, result, "config_dir="+dockerdConfigDir+"\n")
	assert.Contains(t, result, `proxy="${HTTPS_PROXY/@$host_alias:/@$host_ip:}"`)
	assert.Contains(t, result, `export DOCKER_CONFIG="$config_dir"`)
	assert.Contains(t, result, "entrypoint="+entrypointPath+"\n")
	assert.Contains(t, result, `exec "$entrypoint" "$@"`)

	// Assert - drops back to the tool user
	assert.Contains(t, result, "USER copilot\n")
	assert.Regexp(t, `ENTRYPOINT \["`+dockerdEntrypoint+`"\]\s*$`, result)
}
