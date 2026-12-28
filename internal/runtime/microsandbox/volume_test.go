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
	disks := []sandbox.Mount{
		{Source: "old", Target: "/workspace/old", Named: true, Disk: true},
		{Source: "new", Target: "/workspace/new", Named: true, Disk: true},
	}
	rs := sandbox.RunSpec{
		RunID:  testRunID,
		Image:  "agentic-claude",
		Mounts: disks,
	}

	for _, tc := range []struct {
		name    string
		mounts  []sandbox.Mount
		fail    map[string]error
		want    [][]string
		wantErr string
	}{
		{
			name:   "leaves other named volumes alone",
			mounts: []sandbox.Mount{{Source: "maven", Target: "/cache", Named: true}},
		},
		{
			name:   "checks an existing disk and creates a missing one",
			mounts: disks,
			want: [][]string{
				list,
				diskUsersArgs("old-disk"),
				{"volume", "create", "--quiet", "agentic-new-disk-setup"},
				diskCreateArgs("new-disk"),
				diskSetupArgs(rs, "new-disk"),
				{"volume", "rm", "agentic-new-disk-setup"},
			},
		},
		{
			name:    "a failed listing creates nothing",
			mounts:  disks,
			fail:    map[string]error{"volume ls": errors.New("boom")},
			want:    [][]string{list},
			wantErr: "list msb volumes: boom",
		},
		{
			name:    "stops at the first disk that fails",
			mounts:  disks,
			fail:    map[string]error{"ls": errors.New("boom")},
			want:    [][]string{list, diskUsersArgs("old-disk")},
			wantErr: "list the VMs using msb disk old-disk: boom",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			out := map[string]string{
				"volume ls": "agentic-old-disk\nagentic-new\n",
				"ls":        "[]",
			}
			client, calls := stubCommands(out, tc.fail)
			spec := rs
			spec.Mounts = tc.mounts

			// Act
			err := client.EnsureDisks(spec)

			// Assert
			assertError(t, tc.wantErr, err)
			assert.Equal(t, tc.want, *calls)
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

func Test_Client_ensureDisk(t *testing.T) {
	rs := sandbox.RunSpec{RunID: testRunID, Image: "agentic-claude"}
	users := diskUsersArgs("app-disk")
	remove := []string{"volume", "rm", "agentic-app-disk"}
	mark := []string{"volume", "create", "--quiet", "agentic-app-disk-setup"}
	create := diskCreateArgs("app-disk")
	setup := diskSetupArgs(rs, "app-disk")
	unmark := []string{"volume", "rm", "agentic-app-disk-setup"}

	for _, tc := range []struct {
		name     string
		existing []string
		want     [][]string
	}{
		{
			name: "creates a missing disk",
			want: [][]string{mark, create, setup, unmark},
		},
		{
			name:     "only checks a finished disk",
			existing: []string{"app-disk"},
			want:     [][]string{users},
		},
		{
			name:     "recreates a disk whose setup was interrupted",
			existing: []string{"app-disk", "app-disk-setup"},
			want:     [][]string{users, remove, create, setup, unmark},
		},
		{
			name:     "reuses the mark of a disk that was never created",
			existing: []string{"app-disk-setup"},
			want:     [][]string{create, setup, unmark},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			client, calls := stubCommands(map[string]string{"ls": "[]"}, nil)

			// Act
			err := client.ensureDisk(rs, "app-disk", tc.existing)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tc.want, *calls)
		})
	}
}

func Test_Client_recreateDisk(t *testing.T) {
	users := diskUsersArgs("app-disk")

	for _, tc := range []struct {
		name    string
		fail    map[string]error
		want    [][]string
		wantErr string
	}{
		{
			name:    "keeps a disk that isn't free",
			fail:    map[string]error{"ls": errors.New("boom")},
			want:    [][]string{users},
			wantErr: "list the VMs using msb disk app-disk: boom",
		},
		{
			name:    "creates nothing if it can't remove the disk",
			fail:    map[string]error{"volume rm": errors.New("boom")},
			want:    [][]string{users, {"volume", "rm", "agentic-app-disk"}},
			wantErr: "remove msb volume app-disk: boom",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			client, calls := stubCommands(map[string]string{"ls": "[]"}, tc.fail)

			// Act
			err := client.recreateDisk(sandbox.RunSpec{}, "app-disk")

			// Assert
			require.EqualError(t, err, tc.wantErr)
			assert.Equal(t, tc.want, *calls)
		})
	}
}

func Test_Client_createNewDisk(t *testing.T) {
	// Arrange
	fail := map[string]error{"volume create": errors.New("boom")}
	client, calls := stubCommands(nil, fail)

	// Act
	err := client.createNewDisk(sandbox.RunSpec{}, "app-disk")

	// Assert
	require.EqualError(t, err, "mark msb disk app-disk as pending: boom")
	assert.Equal(t, [][]string{{"volume", "create", "--quiet", "agentic-app-disk-setup"}}, *calls)
}

func Test_Client_checkDiskFree(t *testing.T) {
	for _, tc := range []struct {
		name    string
		vms     string
		fail    map[string]error
		wantErr string
	}{
		{name: "accepts a disk no VM uses", vms: "[]"},
		{
			name: "refuses a disk another run uses",
			vms:  `[{"name": "vm-1"}]`,
			wantErr: "disk app-disk is in use by another run; wait until it ends, " +
				`or set sandbox_dirs_storage = "directory" to run in parallel`,
		},
		{
			name:    "returns a listing error",
			fail:    map[string]error{"ls": errors.New("boom")},
			wantErr: "list the VMs using msb disk app-disk: boom",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			client, calls := stubCommands(map[string]string{"ls": tc.vms}, tc.fail)

			// Act
			err := client.checkDiskFree("app-disk")

			// Assert
			assertError(t, tc.wantErr, err)
			assert.Equal(t, [][]string{diskUsersArgs("app-disk")}, *calls)
		})
	}
}

func Test_Client_createDisk(t *testing.T) {
	rs := sandbox.RunSpec{RunID: testRunID, Image: "agentic-claude"}
	create := []string{"volume", "create", "--quiet", "--kind=disk", "--size=20G", "agentic-app-disk"}
	setup := diskSetupArgs(rs, "app-disk")
	remove := []string{"volume", "rm", "agentic-app-disk"}
	unmark := []string{"volume", "rm", "agentic-app-disk-setup"}

	for _, tc := range []struct {
		name    string
		fail    map[string]error
		want    [][]string
		wantErr string
	}{
		{
			name: "creates and sets up the disk",
			want: [][]string{create, setup, unmark},
		},
		{
			name:    "a failed create removes only the mark",
			fail:    map[string]error{"volume create": errors.New("already exists")},
			want:    [][]string{create, unmark},
			wantErr: "create msb disk app-disk: already exists",
		},
		{
			name:    "returns an error removing the mark",
			fail:    map[string]error{"volume rm": errors.New("boom")},
			want:    [][]string{create, setup, unmark},
			wantErr: "remove msb volume app-disk-setup: boom",
		},
		{
			name:    "a failed setup keeps the mark",
			fail:    map[string]error{"run": errors.New("boom")},
			want:    [][]string{create, setup, remove},
			wantErr: "set up msb disk app-disk: boom",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			client, calls := stubCommands(nil, tc.fail)

			// Act
			err := client.createDisk(rs, "app-disk")

			// Assert
			assertError(t, tc.wantErr, err)
			assert.Equal(t, tc.want, *calls)
		})
	}
}

func Test_Client_setUpDisk(t *testing.T) {
	rs := sandbox.RunSpec{RunID: testRunID, Image: "agentic-claude"}
	setup := diskSetupArgs(rs, "app-disk")
	remove := []string{"volume", "rm", "agentic-app-disk"}

	for _, tc := range []struct {
		name    string
		fail    map[string]error
		want    [][]string
		wantErr string
	}{
		{
			name: "keeps a disk it set up",
			want: [][]string{setup},
		},
		{
			name:    "removes a disk it can't set up",
			fail:    map[string]error{"run": errors.New("boom")},
			want:    [][]string{setup, remove},
			wantErr: "set up msb disk app-disk: boom",
		},
		{
			name: "reports a disk it couldn't remove",
			fail: map[string]error{
				"run":       errors.New("boom"),
				"volume rm": errors.New("in use"),
			},
			want:    [][]string{setup, remove},
			wantErr: "set up msb disk app-disk: boom\nremove msb volume app-disk: in use",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			client, calls := stubCommands(nil, tc.fail)

			// Act
			err := client.setUpDisk(rs, "app-disk")

			// Assert
			assertError(t, tc.wantErr, err)
			assert.Equal(t, tc.want, *calls)
		})
	}
}

func Test_diskSetupArgs(t *testing.T) {
	// Arrange
	rs := sandbox.RunSpec{RunID: testRunID, Image: "agentic-claude"}

	// Act
	args := diskSetupArgs(rs, "app-disk")

	// Assert
	assert.Equal(t, []string{
		"run",
		"--quiet",
		"--label=" + projectLabel,
		"--label=" + runLabel(testRunID),
		"--label=agentic.disk.app-disk=true",
		"--user=0:0",
		"--no-net",
		"--no-tty",
		"--no-stdin",
		"--mount-named=agentic-app-disk:/vol:kind=disk,size=20G",
		"--entrypoint=/bin/sh",
		"agentic-claude",
		"--",
		"-c",
		"rm -rf /vol/lost+found && chown " + platform.HostUser().String() + " /vol",
	}, args)
}

// diskUsersArgs returns the args that list the running VMs using disk.
func diskUsersArgs(disk string) []string {
	return []string{
		"ls",
		"--running",
		"--label=agentic.disk." + disk + "=true",
		"--format=json",
	}
}

// stubCommands answers msb by subcommand, e.g. "volume rm", and records the args.
func stubCommands(out map[string]string, fail map[string]error) (*Client, *[][]string) {
	var calls [][]string
	client := newTestClient(&fakeRunner{run: func(args ...string) (string, error) {
		calls = append(calls, args)

		command := args[0]
		if command == "volume" {
			command += " " + args[1]
		}

		return out[command], fail[command]
	}})

	return client, &calls
}

// assertError checks err's text, or that there is no error if want is empty.
func assertError(t *testing.T, want string, err error) {
	t.Helper()

	if want == "" {
		require.NoError(t, err)
		return
	}

	require.EqualError(t, err, want)
}
