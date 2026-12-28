package microsandbox

import (
	"errors"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/infra/platform"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClient_EnsureDisks(t *testing.T) {
	list := []string{"volume", "ls", "--quiet"}
	create := []string{"volume", "create", "--quiet", "--kind=disk", "--size=20G", "agentic-app-node_modules-disk"}
	setup := []string{
		"run",
		"--quiet",
		"--label=" + projectLabel,
		"--label=" + runLabel(testRunID),
		"--label=agentic.disk.app-node_modules-disk=true",
		"--user=0:0",
		"--no-net",
		"--no-tty",
		"--no-stdin",
		"--mount-named=agentic-app-node_modules-disk:/vol:kind=disk,size=20G",
		"--entrypoint=/bin/sh",
		"agentic-claude",
		"--",
		"-c",
		"rm -rf /vol/lost+found && chown " + platform.HostUser().String() + " /vol",
	}
	users := []string{"ls", "--running", "--label=agentic.disk.app-node_modules-disk=true", "--format=json"}
	remove := []string{"volume", "rm", "agentic-app-node_modules-disk"}
	diskMount := sandbox.Mount{
		Source: "app-node_modules",
		Target: "/workspace/node_modules",
		Named:  true,
		Disk:   true,
	}

	for _, tc := range []struct {
		name    string
		mount   sandbox.Mount
		volumes string
		vms     string
		fail    map[string]error // by msb subcommand, "vms" for msb ls
		want    [][]string
		wantErr string
	}{
		{
			name:  "leaves other named volumes alone",
			mount: sandbox.Mount{Source: "maven", Target: "/cache", Named: true},
		},
		{
			name:    "reuses an existing disk",
			mount:   diskMount,
			volumes: "agentic-app-node_modules-disk\n",
			vms:     "[]",
			want:    [][]string{list, users},
		},
		{
			name:    "refuses a disk another run uses",
			mount:   diskMount,
			volumes: "agentic-app-node_modules-disk\n",
			vms:     `[{"name": "vm-1"}]`,
			want:    [][]string{list, users},
			wantErr: "disk app-node_modules-disk is in use by another run; wait until it ends, " +
				`or set sandbox_dirs_storage = "directory" to run in parallel`,
		},
		{
			name:    "returns an error listing a disk's VMs",
			mount:   diskMount,
			volumes: "agentic-app-node_modules-disk\n",
			fail:    map[string]error{"vms": errors.New("boom")},
			want:    [][]string{list, users},
			wantErr: "list the VMs using msb disk app-node_modules-disk: boom",
		},
		{
			name:    "creates and sets up a missing disk next to its directory volume",
			mount:   diskMount,
			volumes: "agentic-app-node_modules\n",
			want:    [][]string{list, create, setup},
		},
		{
			name:    "returns a listing error",
			mount:   diskMount,
			fail:    map[string]error{"ls": errors.New("boom")},
			want:    [][]string{list},
			wantErr: "list msb volumes: boom",
		},
		{
			name:    "a failed create removes nothing",
			mount:   diskMount,
			fail:    map[string]error{"create": errors.New("already exists")},
			want:    [][]string{list, create},
			wantErr: "create msb disk app-node_modules-disk: already exists",
		},
		{
			name:    "a failed setup removes the disk",
			mount:   diskMount,
			fail:    map[string]error{"run": errors.New("boom")},
			want:    [][]string{list, create, setup, remove},
			wantErr: "set up msb disk app-node_modules-disk: boom",
		},
		{
			name:  "reports a disk it couldn't remove",
			mount: diskMount,
			fail: map[string]error{
				"run": errors.New("boom"),
				"rm":  errors.New("in use"),
			},
			want: [][]string{list, create, setup, remove},
			wantErr: "set up msb disk app-node_modules-disk: boom\n" +
				"remove msb volume app-node_modules-disk: in use",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			var calls [][]string
			client := newTestClient(&fakeRunner{run: func(args ...string) (string, error) {
				calls = append(calls, args)
				if args[0] == "ls" {
					return tc.vms, tc.fail["vms"]
				}
				command := args[0]
				if command == "volume" {
					command = args[1]
				}
				return tc.volumes, tc.fail[command]
			}})
			rs := sandbox.RunSpec{
				RunID:  testRunID,
				Image:  "agentic-claude",
				Mounts: []sandbox.Mount{tc.mount},
			}

			// Act
			err := client.EnsureDisks(rs)

			// Assert
			if tc.wantErr == "" {
				require.NoError(t, err)
			} else {
				require.EqualError(t, err, tc.wantErr)
			}
			assert.Equal(t, tc.want, calls)
		})
	}
}

func TestListVolumeNames(t *testing.T) {
	t.Run("returns agentic's volumes without their prefix", func(t *testing.T) {
		// Arrange
		client, args := stubRun("agentic-maven\nown-cache\nagentic-gradle\n\n", nil)

		// Act
		names, err := client.ListVolumeNames()

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []string{"volume", "ls", "--quiet"}, *args)
		assert.Equal(t, []string{"maven", "gradle"}, names)
	})

	t.Run("returns a listing error", func(t *testing.T) {
		// Arrange
		client, _ := stubRun("", errors.New("boom"))

		// Act
		_, err := client.ListVolumeNames()

		// Assert
		assert.ErrorContains(t, err, "list msb volumes: boom")
	})
}

func TestRemoveVolume(t *testing.T) {
	t.Run("removes the prefixed volume", func(t *testing.T) {
		// Arrange
		client, args := stubRun("", nil)

		// Act
		err := client.RemoveVolume("maven")

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []string{"volume", "rm", "agentic-maven"}, *args)
	})

	t.Run("returns a remove error", func(t *testing.T) {
		// Arrange
		client, _ := stubRun("", errors.New("in use"))

		// Act
		err := client.RemoveVolume("maven")

		// Assert
		assert.ErrorContains(t, err, "remove msb volume maven: in use")
	})
}
