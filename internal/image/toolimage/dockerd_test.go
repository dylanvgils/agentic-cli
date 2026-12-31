package toolimage

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/image/buildsteps/scripttest"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
	assert.Contains(t, result, "COPY --chmod=0755 <<'EOF' "+DockerdEntrypoint)
	assert.Contains(t, result, "agentic_host_alias="+MicrosandboxHostAlias+"\n")
	assert.Contains(t, result, "agentic_config_dir="+dockerdConfigDir+"\n")
	assert.Contains(t, result, "${"+sandbox.DockerConfigDataEnv+":-}")
	assert.Contains(t, result, "${"+sandbox.SkipEntrypointEnv+":-}")
	assert.Contains(t, result, "agentic_entrypoint="+EntrypointPath+"\n")
	assert.Contains(t, result, `exec "$agentic_entrypoint" "$@"`)

	// Assert - drops back to the tool user
	assert.Contains(t, result, "USER copilot\n")
	assert.Regexp(t, `ENTRYPOINT \["`+DockerdEntrypoint+`"\]\s*$`, result)
}

func Test_dockerdEntrypointScript(t *testing.T) {
	const auths = `"auths":{"registry.example.test":{"auth":"dGVzdA=="}}`
	const logins = `{` + auths + `}`
	const routeProxy = "http://agentic:test-token@host.example.test:3128"
	const userProxy = "http://proxy.example.test:3128"

	proxies := func(url string) string {
		return `"proxies":{"default":{"httpProxy":"` + url + `","httpsProxy":"` + url + `","noProxy":"localhost"}}`
	}
	resolved := proxies("http://agentic:test-token@192.0.2.1:3128")

	for _, tc := range []struct {
		name       string
		config     string
		proxy      string
		hostIP     string
		skip       string
		dockerd    string
		args       string
		wantOut    string
		wantConfig string
		wantErr    string
	}{
		{
			name:    "runs the tool's entrypoint without a config",
			args:    "echo hi",
			wantOut: "entrypoint echo hi unset\n",
		},
		{
			name:       "adds the proxy with the host's IP to the logins",
			config:     logins,
			proxy:      routeProxy,
			hostIP:     "192.0.2.1",
			args:       "echo hi",
			wantOut:    "entrypoint echo hi {config}\n",
			wantConfig: `{` + auths + `,` + resolved + `}`,
		},
		{
			name:       "keeps the logins when the host doesn't resolve",
			config:     logins,
			proxy:      routeProxy,
			args:       "echo hi",
			wantOut:    "entrypoint echo hi {config}\n",
			wantConfig: logins,
			wantErr:    "warning: can't resolve host.example.test, so inner containers get no proxy\n",
		},
		{
			name:       "passes on the user's own proxy without logins",
			proxy:      userProxy,
			args:       "echo hi",
			wantOut:    "entrypoint echo hi {config}\n",
			wantConfig: `{` + proxies(userProxy) + `}`,
		},
		{
			name:       "runs the command without the tool's entrypoint once dockerd answers",
			config:     logins,
			skip:       "1",
			dockerd:    "starting",
			args:       "docker pull",
			wantOut:    "pulled\n",
			wantConfig: logins,
		},
		{
			name:       "runs the command when dockerd never answers",
			config:     logins,
			skip:       "1",
			args:       "echo hi",
			wantOut:    "hi\n",
			wantConfig: logins,
			wantErr:    "warning: dockerd didn't answer within 1 seconds\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			dir := t.TempDir()
			entrypoint := filepath.Join(dir, "entrypoint")
			script := "#!/bin/sh\necho \"entrypoint $* ${DOCKER_CONFIG-unset}\"\n"
			require.NoError(t, os.WriteFile(entrypoint, []byte(script), 0o755))

			vars := defaultDockerdEntrypointVars()
			vars.Entrypoint = entrypoint
			vars.HostAlias = "host.example.test"
			vars.ConfigDir = filepath.Join(dir, "config")
			vars.DockerdTimeout = 1

			binDir := filepath.Join(dir, "bin")
			scripttest.StubCommand(t, binDir, "docker")
			env := []string{
				scripttest.StubCommand(t, binDir, "getent"),
				"FAKE_HOST_IP=" + tc.hostIP,
				"FAKE_DOCKERD=" + tc.dockerd,
				"HTTPS_PROXY=" + tc.proxy,
				"NO_PROXY=localhost",
				"AGENTIC_DOCKER_CONFIG=" + base64.StdEncoding.EncodeToString([]byte(tc.config)),
				"AGENTIC_SKIP_ENTRYPOINT=" + tc.skip,
			}

			// Act
			out, stderr := scripttest.Run(t, scripttest.Script{
				Text: "set -- " + tc.args + "\n" + dockerdEntrypointScriptText,
				Vars: vars,
				Env:  env,
			})

			// Assert
			wantOut := strings.ReplaceAll(tc.wantOut, "{config}", vars.ConfigDir)
			assert.Equal(t, wantOut, out)
			assert.Equal(t, tc.wantErr, stderr)

			if tc.wantConfig == "" {
				assert.NoDirExists(t, vars.ConfigDir)
				return
			}

			content, err := os.ReadFile(filepath.Join(vars.ConfigDir, "config.json"))
			require.NoError(t, err)
			assert.JSONEq(t, tc.wantConfig, string(content))
		})
	}
}

func Test_dockerdEntrypointScript_keepsUserEnv(t *testing.T) {
	// Arrange
	dir := t.TempDir()
	vars := defaultDockerdEntrypointVars()
	vars.Entrypoint = "env"
	vars.ConfigDir = filepath.Join(dir, "config")
	userEnv := []string{
		"config=test-config",
		"config_dir=test-dir",
		"dockerd_timeout=test-timeout",
		"entrypoint=test-entrypoint",
		"host_alias=test-alias",
		"proxy=test-proxy",
		"skip_entrypoint=test-skip",
	}
	env := append([]string{
		"PATH=/usr/bin:/bin",
		"HTTPS_PROXY=http://proxy.example.test:3128",
	}, userEnv...)

	// Act
	out, _ := scripttest.Run(t, scripttest.Script{
		Text: "set --\n" + dockerdEntrypointScriptText,
		Vars: vars,
		Env:  env,
	})

	// Assert
	assert.Subset(t, strings.Split(out, "\n"), userEnv)
}
