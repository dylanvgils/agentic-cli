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

func Test_Client_ensureDisk(t *testing.T) {
	rs := sandbox.RunSpec{RunID: testRunID, Image: "agentic-claude"}
	users := diskUsersArgs("app-disk")
	mark := []string{"volume", "create", "--quiet", "agentic-app-disk-setup"}
	create := diskCreateArgs("app-disk")
	setup := diskSetupArgs(rs, "app-disk")
	unmark := []string{"volume", "rm", "agentic-app-disk-setup"}

	for _, tc := range []struct {
		name     string
		existing []string
		fail     map[string]error
		want     [][]string
		wantErr  string
	}{
		{
			name: "creates a missing disk",
			want: [][]string{mark, create, setup, unmark},
		},
		{
			name:     "reuses the mark of a disk that was never created",
			existing: []string{"app-disk-setup"},
			want:     [][]string{create, setup, unmark},
		},
		{
			name:     "only checks a finished disk",
			existing: []string{"app-disk"},
			want:     [][]string{users},
		},
		{
			name:     "finishes an interrupted setup",
			existing: []string{"app-disk", "app-disk-setup"},
			want:     [][]string{users, setup, unmark},
		},
		{
			name:     "sets up no disk that isn't free",
			existing: []string{"app-disk", "app-disk-setup"},
			fail:     map[string]error{"ls": errors.New("boom")},
			want:     [][]string{users},
			wantErr:  "list the VMs using msb disk app-disk: boom",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			client, calls := stubCommands(map[string]string{"ls": "[]"}, tc.fail)

			// Act
			err := client.ensureDisk(rs, "app-disk", tc.existing)

			// Assert
			assertError(t, tc.wantErr, err)
			assert.Equal(t, tc.want, *calls)
		})
	}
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
	mark := []string{"volume", "create", "--quiet", "agentic-app-disk-setup"}
	create := []string{"volume", "create", "--quiet", "--kind=disk", "--size=20G", "agentic-app-disk"}

	for _, tc := range []struct {
		name    string
		marked  bool
		want    [][]string
		wantErr string
	}{
		{
			name:    "creates no disk it can't mark",
			want:    [][]string{mark},
			wantErr: "mark msb disk app-disk as pending: boom",
		},
		{
			name:    "sets up no disk it can't create",
			marked:  true,
			want:    [][]string{create},
			wantErr: "create msb disk app-disk: boom",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			fail := map[string]error{"volume create": errors.New("boom")}
			client, calls := stubCommands(nil, fail)

			// Act
			err := client.createDisk(sandbox.RunSpec{}, "app-disk", tc.marked)

			// Assert
			require.EqualError(t, err, tc.wantErr)
			assert.Equal(t, tc.want, *calls)
		})
	}
}

func Test_Client_setUpDisk(t *testing.T) {
	rs := sandbox.RunSpec{RunID: testRunID, Image: "agentic-claude"}
	setup := diskSetupArgs(rs, "app-disk")
	unmark := []string{"volume", "rm", "agentic-app-disk-setup"}

	for _, tc := range []struct {
		name    string
		fail    map[string]error
		want    [][]string
		wantErr string
	}{
		{
			name: "removes the mark after the setup",
			want: [][]string{setup, unmark},
		},
		{
			name:    "a failed setup keeps the mark",
			fail:    map[string]error{"run": errors.New("boom")},
			want:    [][]string{setup},
			wantErr: "set up msb disk app-disk: boom",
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
