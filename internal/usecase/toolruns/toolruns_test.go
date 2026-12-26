package toolruns

import (
	"errors"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams/iostreamstest"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker/dockertest"
	"github.com/dylanvgils/agentic-cli/internal/runtime/microsandbox"
	"github.com/dylanvgils/agentic-cli/internal/runtime/microsandbox/microsandboxtest"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_Service_List(t *testing.T) {
	d := &dockertest.Fake{ListRunningContainersFn: func() ([]*docker.ContainerInfo, error) {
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
	}}
	msb := &microsandboxtest.Fake{ListRunningFn: func() ([]*microsandbox.Sandbox, error) {
		return []*microsandbox.Sandbox{
			{
				Name:      "vm-1",
				Image:     "agentic-opencode:latest",
				Namespace: "agentic",
				Tool:      "opencode",
				Status:    "running",
			},
		}, nil
	}, PortsFn: func(string) ([]microsandbox.PublishedPort, error) {
		return []microsandbox.PublishedPort{
			{
				HostBind:  "127.0.0.1",
				HostPort:  3000,
				GuestPort: 3000,
				Protocol:  "tcp",
			},
			{
				HostBind:  "127.0.0.1",
				HostPort:  8080,
				GuestPort: 80,
				Protocol:  "tcp",
			},
		}, nil
	}}
	claude := Run{
		Tool:      "claude",
		Namespace: "agentic",
		Runtime:   sandbox.RuntimeDocker,
		Image:     "agentic-claude",
		Status:    "Up 5 minutes",
		Name:      "agentic-claude-ab12",
		Ports:     "3000->3000/tcp",
	}
	copilot := Run{
		Tool:      "copilot",
		Namespace: "other",
		Runtime:   sandbox.RuntimeDocker,
		Image:     "other-copilot",
		Status:    "Up 1 minute",
		Name:      "other-copilot-cd34",
	}
	opencode := Run{
		Tool:      "opencode",
		Namespace: "agentic",
		Runtime:   sandbox.RuntimeMicrosandbox,
		Image:     "agentic-opencode:latest",
		Status:    "running",
		Name:      "vm-1",
		Ports:     "3000->3000/tcp, 8080->80/tcp",
	}

	t.Run("joins every runtime's runs in the namespace without sidecars", func(t *testing.T) {
		// Arrange
		svc := New(d, msb)

		// Act
		runs := svc.List("agentic")

		// Assert
		assert.Equal(t, []Run{claude, opencode}, runs)
	})

	t.Run("returns every namespace's runs for an empty namespace", func(t *testing.T) {
		// Arrange
		svc := New(d, msb)

		// Act
		runs := svc.List("")

		// Assert
		assert.Equal(t, []Run{claude, copilot, opencode}, runs)
	})
}

func Test_Service_RunningImages(t *testing.T) {
	d := &dockertest.Fake{ListRunningContainersFn: func() ([]*docker.ContainerInfo, error) {
		return []*docker.ContainerInfo{
			{Image: "agentic-claude", Tool: "claude"},
			{Image: "agentic-proxy"},
		}, nil
	}}

	t.Run("joins every runtime's images, sidecars included", func(t *testing.T) {
		// Arrange
		msb := &microsandboxtest.Fake{ListRunningFn: func() ([]*microsandbox.Sandbox, error) {
			return []*microsandbox.Sandbox{{Image: "agentic-opencode", Tool: "opencode"}}, nil
		}}
		svc := New(d, msb)

		// Act
		running, err := svc.RunningImages()

		// Assert
		require.NoError(t, err)
		assert.Equal(t, map[string]bool{
			"agentic-claude":   true,
			"agentic-proxy":    true,
			"agentic-opencode": true,
		}, running)
	})

	t.Run("fails when msb can't list its VMs", func(t *testing.T) {
		// Arrange
		errList := errors.New("msb error")
		msb := &microsandboxtest.Fake{ListRunningFn: func() ([]*microsandbox.Sandbox, error) { return nil, errList }}
		svc := New(d, msb)

		// Act
		_, err := svc.RunningImages()

		// Assert
		assert.ErrorIs(t, err, errList)
	})
}

func Test_Service_RunningTools(t *testing.T) {
	t.Run("joins every runtime's tools in any namespace", func(t *testing.T) {
		// Arrange
		d := &dockertest.Fake{ListRunningContainersFn: func() ([]*docker.ContainerInfo, error) {
			return []*docker.ContainerInfo{{Namespace: "agentic", Tool: "claude"}}, nil
		}}
		msb := &microsandboxtest.Fake{ListRunningFn: func() ([]*microsandbox.Sandbox, error) {
			return []*microsandbox.Sandbox{{Namespace: "other", Tool: "opencode"}}, nil
		}}
		svc := New(d, msb)

		// Act
		running, err := svc.RunningTools()

		// Assert
		require.NoError(t, err)
		assert.Equal(t, map[string]bool{
			"claude":   true,
			"opencode": true,
		}, running)
	})

	errFake := errors.New("list error")
	for _, tc := range []struct {
		name      string
		dockerErr error
		msbErr    error
	}{
		{name: "Docker", dockerErr: errFake},
		{name: "microsandbox", msbErr: errFake},
	} {
		t.Run(tc.name+" error propagates", func(t *testing.T) {
			// Arrange
			d := &dockertest.Fake{ListRunningContainersFn: func() ([]*docker.ContainerInfo, error) {
				return nil, tc.dockerErr
			}}
			msb := &microsandboxtest.Fake{ListRunningFn: func() ([]*microsandbox.Sandbox, error) {
				return nil, tc.msbErr
			}}
			svc := New(d, msb)

			// Act
			_, err := svc.RunningTools()

			// Assert
			require.ErrorIs(t, err, errFake)
		})
	}
}

func Test_Service_Images(t *testing.T) {
	claude := &docker.ImageInfo{
		Image:     "agentic-claude",
		Namespace: "agentic",
		Tool:      "claude",
	}
	unknown := &docker.ImageInfo{
		Image:     "agentic-testtool",
		Namespace: "agentic",
		Tool:      "testtool",
	}
	dockerd := &docker.ImageInfo{
		Image:         "agentic-claude-dockerd",
		Namespace:     "agentic",
		Tool:          "claude",
		DockerdParent: "sha256:test",
	}
	sidecar := &docker.ImageInfo{Image: "agentic-proxy", Tool: "proxy"}

	for _, tc := range []struct {
		name      string
		namespace string
		want      []docker.ImageFilter
	}{
		{
			name:      "namespace narrows the listing",
			namespace: "work",
			want:      []docker.ImageFilter{docker.NamespaceFilter("work")},
		},
		{
			name: "empty namespace lists every namespace",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			var filters []docker.ImageFilter
			d := &dockertest.Fake{ListAllImagesFn: func(f ...docker.ImageFilter) ([]*docker.ImageInfo, error) {
				filters = f
				return []*docker.ImageInfo{claude, unknown, sidecar, dockerd}, nil
			}}

			// Act
			images, err := New(d, &microsandboxtest.Fake{}).Images(tc.namespace)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tc.want, filters)
			assert.Equal(t, []*docker.ImageInfo{claude, unknown}, images, "keeps tool images, known or not")
		})
	}

	t.Run("docker error is returned", func(t *testing.T) {
		// Arrange
		d := &dockertest.Fake{ListAllImagesFn: func(...docker.ImageFilter) ([]*docker.ImageInfo, error) {
			return nil, errors.New("docker daemon not running")
		}}
		svc := New(d, &microsandboxtest.Fake{})

		// Act
		_, err := svc.Images("")

		// Assert
		require.ErrorContains(t, err, "docker daemon not running")
	})
}

func Test_Service_dockerRuns(t *testing.T) {
	t.Run("warns and returns nothing when the daemon is down", func(t *testing.T) {
		// Arrange
		logs := iostreamstest.StubErr(t)
		svc := New(&dockertest.Fake{
			CheckDaemonFn:           func() error { return docker.ErrDaemonNotRunning },
			ListRunningContainersFn: func() ([]*docker.ContainerInfo, error) { return nil, errors.New("unexpected docker call") },
		}, &microsandboxtest.Fake{})

		// Act
		runs := svc.dockerRuns()

		// Assert
		assert.Empty(t, runs)
		assert.Contains(t, logs.String(), "skipping Docker")
	})

	t.Run("warns and returns nothing when listing fails", func(t *testing.T) {
		// Arrange
		logs := iostreamstest.StubErr(t)
		svc := New(&dockertest.Fake{ListRunningContainersFn: func() ([]*docker.ContainerInfo, error) {
			return nil, errors.New("boom")
		}}, &microsandboxtest.Fake{})

		// Act
		runs := svc.dockerRuns()

		// Assert
		assert.Empty(t, runs)
		assert.Contains(t, logs.String(), "list Docker containers: boom")
	})
}

func Test_Service_msbRuns(t *testing.T) {
	t.Run("returns nothing when msb isn't installed", func(t *testing.T) {
		// Arrange
		svc := New(&dockertest.Fake{}, &microsandboxtest.Fake{
			AvailableFn:   func() error { return errors.New("msb not found") },
			ListRunningFn: func() ([]*microsandbox.Sandbox, error) { return nil, errors.New("unexpected msb call") },
		})

		// Act
		runs := svc.msbRuns()

		// Assert
		assert.Empty(t, runs)
	})

	t.Run("warns and returns nothing when listing fails", func(t *testing.T) {
		// Arrange
		logs := iostreamstest.StubErr(t)
		svc := New(&dockertest.Fake{}, &microsandboxtest.Fake{ListRunningFn: func() ([]*microsandbox.Sandbox, error) {
			return nil, errors.New("list msb sandboxes: boom")
		}})

		// Act
		runs := svc.msbRuns()

		// Assert
		assert.Empty(t, runs)
		assert.Contains(t, logs.String(), "list msb sandboxes: boom")
	})

	t.Run("warns and lists a VM without ports when they can't be read", func(t *testing.T) {
		// Arrange
		logs := iostreamstest.StubErr(t)
		svc := New(&dockertest.Fake{}, &microsandboxtest.Fake{
			ListRunningFn: func() ([]*microsandbox.Sandbox, error) {
				return []*microsandbox.Sandbox{{Name: "vm-1"}}, nil
			},
			PortsFn: func(string) ([]microsandbox.PublishedPort, error) {
				return nil, errors.New("inspect msb sandbox vm-1: boom")
			},
		})

		// Act
		runs := svc.msbRuns()

		// Assert
		assert.Equal(t, []Run{{Runtime: sandbox.RuntimeMicrosandbox, Name: "vm-1"}}, runs)
		assert.Contains(t, logs.String(), "inspect msb sandbox vm-1: boom")
	})
}

func Test_Service_msbTools(t *testing.T) {
	t.Run("returns nothing when msb isn't installed", func(t *testing.T) {
		// Arrange
		msb := &microsandboxtest.Fake{
			AvailableFn: func() error { return errors.New("msb not found") },
			ListRunningFn: func() ([]*microsandbox.Sandbox, error) {
				return nil, errors.New("msb error")
			},
		}
		svc := New(&dockertest.Fake{}, msb)

		// Act
		vmTools, err := svc.msbTools()

		// Assert
		require.NoError(t, err)
		assert.Empty(t, vmTools)
	})

	t.Run("a VM with an unknown tool returns error", func(t *testing.T) {
		// Arrange
		msb := &microsandboxtest.Fake{ListRunningFn: func() ([]*microsandbox.Sandbox, error) {
			return []*microsandbox.Sandbox{{Name: "vm-1"}}, nil
		}}
		svc := New(&dockertest.Fake{}, msb)

		// Act
		_, err := svc.msbTools()

		// Assert
		require.EqualError(t, err, "VM vm-1 runs a tool agentic doesn't know")
	})
}

func Test_shownPorts(t *testing.T) {
	for _, tc := range []struct {
		name    string
		entries []string
		want    string
	}{
		{
			name:    "drops the loopback address",
			entries: []string{"127.0.0.1:3000->3000/tcp", "127.0.0.1:8080->80/tcp"},
			want:    "3000->3000/tcp, 8080->80/tcp",
		},
		{
			name:    "keeps another address",
			entries: []string{"0.0.0.0:3000->3000/tcp"},
			want:    "0.0.0.0:3000->3000/tcp",
		},
		{
			name:    "no ports",
			entries: nil,
			want:    "",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			result := shownPorts(tc.entries)

			// Assert
			assert.Equal(t, tc.want, result)
		})
	}
}
