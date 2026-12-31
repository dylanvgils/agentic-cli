package cli

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agentichome"
	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams/iostreamstest"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker/dockertest"
	"github.com/dylanvgils/agentic-cli/internal/runtime/microsandbox"
	"github.com/dylanvgils/agentic-cli/internal/runtime/microsandbox/microsandboxtest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_runStatus(t *testing.T) {
	t.Chdir(t.TempDir())
	stubToolHome(t, t.TempDir())
	noContainers := func() ([]*docker.ContainerInfo, error) { return nil, nil }

	for _, tc := range []struct {
		name   string
		docker *dockertest.Fake
		msb    *microsandboxtest.Fake
		want   string
	}{
		{
			name: "daemon not running reports status without listing containers",
			docker: &dockertest.Fake{
				ContextName:   "desktop-linux",
				CheckDaemonFn: func() error { return docker.ErrDaemonNotRunning },
				ListRunningContainersFn: func() ([]*docker.ContainerInfo, error) {
					return nil, errors.New("listRunningContainers should not be called when the daemon is down")
				},
			},
			want: "Docker:          not running\nDocker context:  desktop-linux\nMicrosandbox:    installed\nVMs running:     0\n",
		},
		{
			name:   "daemon running with no containers prints zero count",
			docker: &dockertest.Fake{ContextName: "desktop-linux", ListRunningContainersFn: noContainers},
			want:   "Docker:              running\nDocker context:      desktop-linux\nMicrosandbox:        installed\nContainers running:  0\nVMs running:         0\n",
		},
		{
			name: "counts running containers and VMs without naming them",
			docker: &dockertest.Fake{
				ContextName: "prod",
				ListRunningContainersFn: func() ([]*docker.ContainerInfo, error) {
					return []*docker.ContainerInfo{{Name: "agentic-claude-ab12", Tool: "claude"}}, nil
				},
			},
			msb: &microsandboxtest.Fake{ListRunningFn: func() ([]*microsandbox.Sandbox, error) {
				return []*microsandbox.Sandbox{{Name: "vm-1", Tool: "claude"}, {Name: "vm-2", Tool: "copilot"}}, nil
			}},
			want: "Docker:              running\nDocker context:      prod\nMicrosandbox:        installed\nContainers running:  1\nVMs running:         2\n",
		},
		{
			name:   "msb list error leaves out the VM count",
			docker: &dockertest.Fake{ContextName: "prod", ListRunningContainersFn: noContainers},
			msb: &microsandboxtest.Fake{ListRunningFn: func() ([]*microsandbox.Sandbox, error) {
				return nil, fmt.Errorf("msb error")
			}},
			want: "Docker:              running\nDocker context:      prod\nMicrosandbox:        installed\nContainers running:  0\n",
		},
		{
			name:   "msb not installed leaves out the VM count",
			docker: &dockertest.Fake{ContextName: "prod", ListRunningContainersFn: noContainers},
			msb:    &microsandboxtest.Fake{AvailableFn: func() error { return fmt.Errorf("msb not found") }},
			want:   "Docker:              running\nDocker context:      prod\nMicrosandbox:        not installed\nContainers running:  0\n",
		},
		{
			name: "context lookup error prints dash",
			docker: &dockertest.Fake{
				CurrentContextFn:        func() (string, error) { return "", fmt.Errorf("docker error") },
				ListRunningContainersFn: noContainers,
			},
			want: "Docker:              running\nDocker context:      -\nMicrosandbox:        installed\nContainers running:  0\nVMs running:         0\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			stubDocker(t, tc.docker)
			stubMicrosandbox(t, cmp.Or(tc.msb, &microsandboxtest.Fake{}))

			// Act
			var err error
			out := iostreamstest.CaptureOut(t, func() { err = runStatus(statusCmd, nil) })

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tc.want, out)
		})
	}

	t.Run("unreadable config warns", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		stubToolHome(t, home)
		path := agentichome.ConfigFile(home)
		require.NoError(t, os.WriteFile(path, []byte("[[["), 0o600))
		stubMicrosandbox(t, &microsandboxtest.Fake{})
		stubDocker(t, &dockertest.Fake{ListRunningContainersFn: noContainers})
		iostreamstest.StubOut(t)
		logs := iostreamstest.StubErr(t)

		// Act
		err := runStatus(statusCmd, nil)

		// Assert
		require.NoError(t, err)
		assert.Contains(t, logs.String(), "agentic: warning: can't read the config: parse "+path)
	})

	t.Run("container list error leaves out the count with a warning", func(t *testing.T) {
		// Arrange
		stubMicrosandbox(t, &microsandboxtest.Fake{})
		stubDocker(t, &dockertest.Fake{
			ContextName: "prod",
			ListRunningContainersFn: func() ([]*docker.ContainerInfo, error) {
				return nil, fmt.Errorf("docker error")
			},
		})
		logBuf := iostreamstest.StubErr(t)

		// Act
		var err error
		out := iostreamstest.CaptureOut(t, func() { err = runStatus(statusCmd, nil) })

		// Assert
		require.NoError(t, err)
		assert.Equal(t, "Docker:          running\nDocker context:  prod\nMicrosandbox:    installed\nVMs running:     0\n", out)
		assert.Equal(t, "agentic: warning: list Docker containers: docker error\n", logBuf.String())
	})
}
