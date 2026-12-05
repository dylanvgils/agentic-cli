package cli

import (
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams/iostreamstest"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker/dockertest"
	"github.com/dylanvgils/agentic-cli/internal/runtime/microsandbox"
	"github.com/dylanvgils/agentic-cli/internal/runtime/microsandbox/microsandboxtest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_runPs(t *testing.T) {
	// Keep the repo's own .agenticrc.toml out of the test
	t.Chdir(t.TempDir())
	stubDocker(t, &dockertest.Fake{CheckDaemonFn: func() error { return nil }})
	stubDocker(t, &dockertest.Fake{ListRunningContainersFn: func() ([]*docker.ContainerInfo, error) {
		return []*docker.ContainerInfo{
			{
				Name:      "agentic-claude-ab12",
				Image:     "agentic-claude",
				Namespace: "agentic",
				Tool:      "claude",
				Status:    "Up 5 minutes",
				Ports:     "127.0.0.1:3000->3000/tcp",
			},
			{
				Name:      "other-copilot-cd34",
				Image:     "other-copilot",
				Namespace: "other",
				Tool:      "copilot",
				Status:    "Up 1 minute",
			},
			{
				// A sidecar, which has no tool
				Name:   "agentic-proxy-ab12",
				Status: "Up 5 minutes",
			},
		}, nil
	}})
	stubMicrosandbox(t, &microsandboxtest.Fake{ListRunningFn: func() ([]*microsandbox.Sandbox, error) {
		return []*microsandbox.Sandbox{
			{
				Name:      "vm-1",
				Image:     "agentic-opencode:latest",
				Namespace: "agentic",
				Tool:      "opencode",
				Status:    "running",
			},
		}, nil
	}})

	t.Run("lists the active namespace's runs on every runtime", func(t *testing.T) {
		// Arrange
		buf := iostreamstest.StubCombined(t)
		cmd := newTestPsCmd(t)

		// Act
		err := runPs(cmd, nil)

		// Assert
		require.NoError(t, err)
		out := buf.String()
		assert.Regexp(t, `claude\s+agentic\s+docker\s+agentic-claude\s+Up 5 minutes\s+3000->3000/tcp\s+agentic-claude-ab12`, out)
		assert.Regexp(t, `opencode\s+agentic\s+microsandbox\s+agentic-opencode:latest\s+running\s+-\s+vm-1`, out)
	})

	t.Run("lists every namespace with --all", func(t *testing.T) {
		// Arrange
		buf := iostreamstest.StubCombined(t)
		cmd := newTestPsCmd(t, "--all")

		// Act
		err := runPs(cmd, nil)

		// Assert
		require.NoError(t, err)
		out := buf.String()
		assert.Regexp(t, `claude\s+agentic\s+docker\s+agentic-claude\s+Up 5 minutes\s+3000->3000/tcp\s+agentic-claude-ab12`, out)
		assert.Regexp(t, `copilot\s+other\s+docker\s+other-copilot\s+Up 1 minute\s+-\s+other-copilot-cd34`, out)
	})

	t.Run("names the namespace when nothing runs in it", func(t *testing.T) {
		// Arrange
		buf := iostreamstest.StubCombined(t)
		cmd := newTestPsCmd(t, "--namespace", "empty")

		// Act
		err := runPs(cmd, nil)

		// Assert
		require.NoError(t, err)
		assert.Contains(t, buf.String(), "no running containers or VMs in namespace \"empty\"")
	})

	t.Run("says so when nothing runs in any namespace", func(t *testing.T) {
		// Arrange
		buf := iostreamstest.StubCombined(t)
		cmd := newTestPsCmd(t, "--all")
		stubDocker(t, &dockertest.Fake{ListRunningContainersFn: func() ([]*docker.ContainerInfo, error) { return nil, nil }})
		stubMicrosandbox(t, &microsandboxtest.Fake{})

		// Act
		err := runPs(cmd, nil)

		// Assert
		require.NoError(t, err)
		assert.Contains(t, buf.String(), "no running containers or VMs\n")
	})
}
