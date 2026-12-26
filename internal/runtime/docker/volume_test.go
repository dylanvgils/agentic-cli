package docker

import (
	"fmt"
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/dylanvgils/agentic-cli/internal/infra/platform"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

func TestEnsureNamedVolumes(t *testing.T) {
	client := newTestClient()
	maven := []sandbox.Mount{{Source: "maven", Target: "/container", Named: true}}

	t.Run("refuses a spec without a host user", func(t *testing.T) {
		// Arrange
		get := stubDockerRunCapture(t, client)

		// Act
		err := client.EnsureNamedVolumes(sandbox.RunSpec{Mounts: maven}, "busybox")

		// Assert
		require.ErrorIs(t, err, errNoHostUser)
		assert.Empty(t, get())
	})

	t.Run("skips bind mounts", func(t *testing.T) {
		// Arrange
		get := stubDockerRunCapture(t, client)

		// Act
		err := client.EnsureNamedVolumes(sandbox.RunSpec{
			User:   &testUser,
			Mounts: []sandbox.Mount{{Source: "/host/path", Target: "/container"}},
		}, "")

		// Assert
		require.NoError(t, err)
		assert.Empty(t, get())
	})

	t.Run("existing volume skips create and chown", func(t *testing.T) {
		// Arrange
		get := stubDockerRunCapture(t, client) // inspect succeeds -> volume exists

		// Act
		err := client.EnsureNamedVolumes(sandbox.RunSpec{User: &testUser, Mounts: maven}, "")

		// Assert
		require.NoError(t, err)
		calls := get()
		require.Len(t, calls, 1)
		assert.Equal(t, []string{"volume", "inspect", "maven"}, calls[0].args)
	})

	t.Run("new volume creates and chowns", func(t *testing.T) {
		// Arrange
		get := stubDockerRunCapture(t, client, "volume inspect")

		// Act
		err := client.EnsureNamedVolumes(sandbox.RunSpec{User: &testUser, Mounts: maven}, "busybox")

		// Assert
		require.NoError(t, err)
		calls := get()
		require.Len(t, calls, 3)
		assert.Equal(t, []string{"volume", "inspect", "maven"}, calls[0].args)
		assert.Equal(t, []string{"volume", "create", "--label=project=agentic-cli", "maven"}, calls[1].args)
		assert.Equal(t, volumeChownArgs("maven", "busybox", testUser), calls[2].args)
	})

	for _, tc := range []struct {
		name    string
		failing string
		wantErr string
	}{
		{
			name:    "create fails returns error",
			failing: "volume create",
			wantErr: "create volume maven: stub: volume create failed",
		},
		{
			name:    "chown fails returns error",
			failing: "run",
			wantErr: "chown volume maven: stub: run failed",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			stubDockerRunCapture(t, client, "volume inspect", tc.failing)

			// Act
			err := client.EnsureNamedVolumes(sandbox.RunSpec{User: &testUser, Mounts: maven}, "")

			// Assert
			assert.EqualError(t, err, tc.wantErr)
		})
	}

	t.Run("multiple volumes", func(t *testing.T) {
		// Arrange
		get := stubDockerRunCapture(t, client, "volume inspect")

		// Act
		err := client.EnsureNamedVolumes(sandbox.RunSpec{User: &testUser, Mounts: []sandbox.Mount{
			{Source: "/host", Target: "/container"},
			{Source: "maven", Target: "/m2", Named: true},
			{Source: "gradle", Target: "/gradle", Named: true},
		}}, "")

		// Assert
		require.NoError(t, err)
		calls := get()
		// Two named volumes: inspect+create+chown each = 6 calls
		assert.Len(t, calls, 6)
		var inspects []string
		for _, c := range calls {
			if c.args[0] == "volume" && c.args[1] == "inspect" {
				inspects = append(inspects, c.args[2])
			}
		}
		assert.Equal(t, []string{"maven", "gradle"}, inspects)
	})
}

func Test_volumeChownArgs(t *testing.T) {
	// Arrange
	root := platform.User{}
	want := hardenedRunArgs(root)
	want = append(want,
		"--cap-add=CHOWN",
		"--volume=maven:/vol",
		"busybox",
		"chown",
		"1000:1000",
		"/vol",
	)

	// Act
	args := volumeChownArgs("maven", "busybox", testUser)

	// Assert
	assert.Equal(t, want, args)
}

func TestCreateVolume(t *testing.T) {
	client := newTestClient()

	t.Run("creates and chowns a missing volume", func(t *testing.T) {
		// Arrange
		get := stubDockerRunCapture(t, client, "volume inspect")

		// Act
		err := client.CreateVolume("maven", "busybox", testUser)

		// Assert
		require.NoError(t, err)
		calls := get()
		require.Len(t, calls, 3)
		wantCreate := []string{
			"volume",
			"create",
			"--label=project=agentic-cli",
			"maven",
		}
		wantChown := volumeChownArgs("maven", "busybox", testUser)
		assert.Equal(t, wantCreate, calls[1].args)
		assert.Equal(t, wantChown, calls[2].args)
	})

	for _, tc := range []struct {
		name    string
		label   string
		wantRun bool
		wantErr string
	}{
		{
			name:    "chowns an existing agentic volume",
			label:   "agentic-cli\n",
			wantRun: true,
		},
		{
			name:    "refuses a volume agentic doesn't manage, leaving its owner alone",
			label:   "other-project\n",
			wantErr: "volume maven already exists and is not agentic-managed",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			ran := false
			stubDockerRun(t, client, func(args ...string) (string, error) {
				if args[0] == "run" {
					ran = true
				}
				return tc.label, nil
			})

			// Act
			err := client.CreateVolume("maven", "busybox", testUser)

			// Assert
			if tc.wantErr == "" {
				require.NoError(t, err)
			} else {
				require.EqualError(t, err, tc.wantErr)
			}
			assert.Equal(t, tc.wantRun, ran)
		})
	}
}

func TestCreateVolume_readsLabelFromStdoutOnly(t *testing.T) {
	// Arrange
	client := newTestClient()
	stubDockerRunFixed(t, client, "WARNING: broken config\nagentic-cli\n", nil)
	fakeOf(client).stream = func(w io.Writer, _ ...string) error {
		_, err := io.WriteString(w, "agentic-cli\n")
		return err
	}

	// Act
	err := client.CreateVolume("maven", "busybox", testUser)

	// Assert
	require.NoError(t, err)
}

func TestListVolumeNames(t *testing.T) {
	client := newTestClient()

	t.Run("lists the project's volume names", func(t *testing.T) {
		// Arrange
		var capturedArgs []string
		stubDockerRun(t, client, func(args ...string) (string, error) {
			capturedArgs = args
			return "maven\ngradle\n", nil
		})

		// Act
		names, err := client.ListVolumeNames()

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []string{"maven", "gradle"}, names)
		assert.Contains(t, capturedArgs, "--quiet")
		assert.Contains(t, capturedArgs, "--filter=label=project=agentic-cli")
	})

	t.Run("empty output returns empty", func(t *testing.T) {
		// Arrange
		stubDockerRunFixed(t, client, "", nil)

		// Act
		names, err := client.ListVolumeNames()

		// Assert
		require.NoError(t, err)
		assert.Empty(t, names)
	})

	t.Run("propagates error", func(t *testing.T) {
		// Arrange
		stubDockerRunCapture(t, client, "volume ls")

		// Act
		_, err := client.ListVolumeNames()

		// Assert
		assert.Error(t, err)
	})
}

func TestRemoveVolume(t *testing.T) {
	client := newTestClient()

	t.Run("valid label calls rm", func(t *testing.T) {
		// Arrange
		var calls []dockerCall
		stubDockerRun(t, client, func(args ...string) (string, error) {
			calls = append(calls, dockerCall{args: args})
			if args[0] == "volume" && args[1] == "inspect" {
				return "agentic-cli\n", nil
			}
			return "", nil
		})

		// Act
		err := client.RemoveVolume("maven")

		// Assert
		require.NoError(t, err)
		require.Len(t, calls, 2)
		assert.Equal(t, "inspect", calls[0].args[1])
		assert.Equal(t, "rm", calls[1].args[1])
		assert.Equal(t, "maven", calls[1].args[2])
	})

	for _, tc := range []struct {
		name       string
		inspectOut string
		inspectErr error
	}{
		{
			name:       "inspect fails returns error",
			inspectErr: fmt.Errorf("stub: volume inspect failed"),
		},
		{
			name:       "wrong label returns error",
			inspectOut: "other-project\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			stubDockerRunFixed(t, client, tc.inspectOut, tc.inspectErr)

			// Act
			err := client.RemoveVolume("maven")

			// Assert
			assert.EqualError(t, err, "'maven' is not an agentic-managed volume")
		})
	}

	t.Run("rm fails propagates error", func(t *testing.T) {
		// Arrange
		stubDockerRun(t, client, func(args ...string) (string, error) {
			if args[0] == "volume" && args[1] == "inspect" {
				return "agentic-cli\n", nil
			}
			return "", fmt.Errorf("stub: volume rm failed")
		})

		// Act
		err := client.RemoveVolume("maven")

		// Assert
		assert.ErrorContains(t, err, "volume rm failed")
	})
}

func Test_volumeSpec(t *testing.T) {
	for _, tc := range []struct {
		name  string
		mount sandbox.Mount
		want  string
	}{
		{name: "bind mount", mount: sandbox.Mount{Source: "/host", Target: "/container"}, want: "/host:/container"},
		{name: "named volume", mount: sandbox.Mount{Source: "maven", Target: "/m2", Named: true}, want: "maven:/m2"},
		{
			name:  "read-only",
			mount: sandbox.Mount{Source: "/host", Target: "/container", ReadOnly: true},
			want:  "/host:/container:ro",
		},
		{
			name:  "options then ro",
			mount: sandbox.Mount{Source: "/host", Target: "/container", ReadOnly: true, Options: []string{"z"}},
			want:  "/host:/container:z,ro",
		},
		{
			name:  "rw kept",
			mount: sandbox.Mount{Source: "/host", Target: "/container", Options: []string{"rw", "z"}},
			want:  "/host:/container:rw,z",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			result := volumeSpec(tc.mount)

			// Assert
			assert.Equal(t, tc.want, result)
		})
	}
}
