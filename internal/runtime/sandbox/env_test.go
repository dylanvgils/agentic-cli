package sandbox

import (
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestIsReservedEnvName(t *testing.T) {
	t.Run("config names are reserved in every run", func(t *testing.T) {
		for _, key := range []string{
			"TOOL_HOME",
			"CONTAINER_HOME",
			"AGENTIC_MARKETPLACES",
			"AGENTIC_MARKETPLACE_PLUGINS",
			"AGENTIC_PROXY_CA",
			"AGENTIC_DOCKER_CONFIG",
			"AGENTIC_SKIP_ENTRYPOINT",
			"AGENTIC_REGISTRY_1",
		} {
			// Act
			reserved := IsReservedEnvName(key, false, false)

			// Assert
			assert.True(t, reserved, key)
		}
	})

	t.Run("proxy names are reserved only with the proxy", func(t *testing.T) {
		for _, key := range []string{"HTTP_PROXY", "https_proxy", "NO_PROXY", "NODE_USE_ENV_PROXY"} {
			// Act
			without, with := IsReservedEnvName(key, false, false), IsReservedEnvName(key, true, false)

			// Assert
			assert.False(t, without, key)
			assert.True(t, with, key)
		}
	})

	t.Run("docker client names are reserved only with dind", func(t *testing.T) {
		for _, key := range []string{
			"DOCKER_HOST",
			"DOCKER_TLS_VERIFY",
			"DOCKER_CERT_PATH",
			"DOCKER_CONTEXT",
			"DOCKER_CONFIG",
		} {
			// Act
			without, with := IsReservedEnvName(key, false, false), IsReservedEnvName(key, false, true)

			// Assert
			assert.False(t, without, key)
			assert.True(t, with, key)
		}
	})

	t.Run("other names are free", func(t *testing.T) {
		for _, key := range []string{"MAVEN_OPTS", "TERM", "DOCKER_BUILDKIT"} {
			// Act
			reserved := IsReservedEnvName(key, true, true)

			// Assert
			assert.False(t, reserved, key)
		}
	})
}

func TestEnvEntry(t *testing.T) {
	// Act
	entry := EnvEntry("KEY", "a=b")

	// Assert
	assert.Equal(t, "KEY=a=b", entry)
}

func TestEnvArg(t *testing.T) {
	// Act
	flag := EnvArg("KEY", "value")

	// Assert
	assert.Equal(t, "--env=KEY=value", flag)
}

func TestProxyEnv(t *testing.T) {
	t.Run("points every proxy var at url", func(t *testing.T) {
		// Act
		env := ProxyEnv("http://proxy.example.test:3128", "localhost")

		// Assert
		assert.Equal(t, []string{
			"HTTP_PROXY=http://proxy.example.test:3128",
			"HTTPS_PROXY=http://proxy.example.test:3128",
			"http_proxy=http://proxy.example.test:3128",
			"https_proxy=http://proxy.example.test:3128",
			"NO_PROXY=localhost",
			"no_proxy=localhost",
			"NODE_USE_ENV_PROXY=1",
		}, env)
	})

	t.Run("sets only reserved proxy names", func(t *testing.T) {
		// Act
		env := ProxyEnv("http://proxy.example.test:3128", "localhost")

		// Assert
		for _, entry := range env {
			key, _, _ := strings.Cut(entry, "=")
			assert.True(t, IsReservedEnvName(key, true, false), key)
		}
	})
}

func TestIsPortableEnvName(t *testing.T) {
	t.Run("accepts letters, digits and underscores", func(t *testing.T) {
		for _, name := range []string{"GH_TOKEN", "_x", "a1"} {
			// Act
			portable := IsPortableEnvName(name)

			// Assert
			assert.True(t, portable, name)
		}
	})

	t.Run("refuses other names", func(t *testing.T) {
		for _, name := range []string{"", "1A", "A-B", "A.B", "A B"} {
			// Act
			portable := IsPortableEnvName(name)

			// Assert
			assert.False(t, portable, name)
		}
	})
}

func TestResolveEnv(t *testing.T) {
	// Arrange
	clearTerminalEnv(t)
	t.Setenv("NO_COLOR", "1")
	t.Setenv("TZ", "America/New_York")

	// Act
	env := ResolveEnv([]string{"NO_COLOR=0", "TZ=UTC"})

	// Assert
	assert.Equal(t, []string{
		"NO_COLOR=1",
		"TZ=America/New_York",
		"NO_COLOR=0",
		"TZ=UTC",
	}, env, "entries come last so they win")
}

func TestEnvArgs(t *testing.T) {
	// Arrange
	clearTerminalEnv(t)
	t.Setenv("TZ", "UTC")

	// Act
	args := EnvArgs([]string{"MAVEN_OPTS=-Dfoo=bar"})

	// Assert
	assert.Equal(t, []string{"--env=TZ=UTC", "--env=MAVEN_OPTS=-Dfoo=bar"}, args)
}

func TestRedactEnvArgs(t *testing.T) {
	// Arrange
	args := []string{
		"run",
		"--env=API_KEY=test-secret",
		"--env=EMPTY=",
		"--env=FORWARDED",
		"--network=agentic-net",
		"--environment=kept",
	}

	// Act
	redacted := RedactEnvArgs(args)

	// Assert
	assert.Equal(t, []string{
		"run",
		"--env=API_KEY=***",
		"--env=EMPTY=***",
		"--env=FORWARDED",
		"--network=agentic-net",
		"--environment=kept",
	}, redacted)
	assert.Equal(t, "--env=API_KEY=test-secret", args[1])
}

func Test_terminalEnv(t *testing.T) {
	t.Run("forwards each set terminal var from the host", func(t *testing.T) {
		// Arrange
		t.Setenv("COLORTERM", "truecolor")
		t.Setenv("TERM", "xterm-256color")
		t.Setenv("TERM_PROGRAM", "tmux")
		t.Setenv("TERM_PROGRAM_VERSION", "3.8")
		t.Setenv("NO_COLOR", "1")
		t.Setenv("FORCE_COLOR", "1")

		// Act
		env := terminalEnv()

		// Assert
		assert.Equal(t, []string{
			"COLORTERM=truecolor",
			"TERM=xterm-256color",
			"TERM_PROGRAM=tmux",
			"TERM_PROGRAM_VERSION=3.8",
			"NO_COLOR=1",
			"FORCE_COLOR=1",
		}, env)
	})

	t.Run("skips unset terminal vars", func(t *testing.T) {
		// Arrange
		clearTerminalEnv(t)
		t.Setenv("TERM", "xterm-256color")

		// Act
		env := terminalEnv()

		// Assert
		assert.Equal(t, []string{"TERM=xterm-256color"}, env)
	})
}

func Test_timezoneEnv(t *testing.T) {
	t.Run("forwards the host timezone", func(t *testing.T) {
		// Act
		env := timezoneEnv("Europe/Amsterdam")

		// Assert
		assert.Equal(t, []string{"TZ=Europe/Amsterdam"}, env)
	})

	t.Run("empty when the timezone can't be detected", func(t *testing.T) {
		// Act
		env := timezoneEnv("")

		// Assert
		assert.Empty(t, env)
	})
}

func Test_entryEnv(t *testing.T) {
	// Arrange
	t.Setenv("CI", "true")
	os.Unsetenv("AGENTIC_NONEXISTENT_VAR") //nolint:errcheck

	// Act
	env := entryEnv([]string{"MAVEN_OPTS=-Dfoo=bar", "CI", "AGENTIC_NONEXISTENT_VAR"})

	// Assert
	assert.Equal(t, []string{
		"MAVEN_OPTS=-Dfoo=bar",
		"CI",
	}, env, "a set bare key stays bare, so its value stays out of argv")
}
