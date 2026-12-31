package docker

import (
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/image/toolimage"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildRunArgs(t *testing.T) {
	t.Run("refuses without a host user", func(t *testing.T) {
		// Act
		_, err := buildRunArgs(toolRun{RunSpec: sandbox.RunSpec{Image: "agentic-claude"}}, nil, nil)

		// Assert
		assert.ErrorContains(t, err, "no host user", "without --user the tool would run as the image's user")
	})

	t.Run("forwards a bare env key without its value", func(t *testing.T) {
		// Arrange
		t.Setenv("AGENTIC_TEST_TOKEN", "test-secret")
		rs := toolRun{RunSpec: sandbox.RunSpec{Image: "agentic-claude", User: &testUser, Env: []string{"AGENTIC_TEST_TOKEN"}}}

		// Act
		args, err := buildRunArgs(rs, nil, nil)

		// Assert
		require.NoError(t, err)
		assert.Contains(t, args, "--env=AGENTIC_TEST_TOKEN")
		assert.NotContains(t, args, "--env=AGENTIC_TEST_TOKEN=test-secret", "the value would show in the host's process list")
	})
}

func TestBuildBaseArgs(t *testing.T) {
	t.Run("security flags", func(t *testing.T) {
		// Act
		args := buildBaseArgs(toolRun{RunSpec: sandbox.RunSpec{Image: "agentic-claude", User: &testUser}}, nil)

		// Assert
		assert.Contains(t, args, "run")
		assert.Contains(t, args, "--rm")
		assert.Contains(t, args, "--read-only")
		assert.Contains(t, args, "--pull=never")
		assert.Contains(t, args, "--cap-drop=ALL")
		assert.Contains(t, args, "--security-opt=no-new-privileges:true")
		assert.Contains(t, args, "--user="+testUser.String())
	})

	t.Run("names, labels and limits the container from the spec", func(t *testing.T) {
		// Arrange
		rs := toolRun{RunSpec: sandbox.RunSpec{
			Image:  "agentic-claude",
			User:   &testUser,
			Limits: sandbox.ResourceLimits{PidsLimit: "512", CPUs: "2", Memory: "2g"},
		}, container: "agentic-claude-0123456789ab"}

		// Act
		args := buildBaseArgs(rs, nil)

		// Assert
		assert.Contains(t, args, "--name=agentic-claude-0123456789ab")
		assert.Contains(t, args, "--label=project=agentic-cli")
		assert.Contains(t, args, "--pids-limit=512")
		assert.Contains(t, args, "--cpus=2")
		assert.Contains(t, args, "--memory=2g")
	})

	t.Run("labels the owner it's given", func(t *testing.T) {
		// Arrange
		rs := toolRun{RunSpec: sandbox.RunSpec{Image: "agentic-claude", User: &testUser}}

		// Act
		args := buildBaseArgs(rs, []string{"--label=example=owner"})

		// Assert
		assert.Contains(t, args, "--label=example=owner")
	})
}

func TestBuildTTYArgs(t *testing.T) {
	t.Run("returns -it when terminal", func(t *testing.T) {
		// Act
		args := buildTTYArgs(sandbox.RunSpec{TTY: true})

		// Assert
		assert.Equal(t, []string{"--interactive", "--tty"}, args)
	})

	t.Run("empty when not a terminal", func(t *testing.T) {
		// Act
		args := buildTTYArgs(sandbox.RunSpec{})

		// Assert
		assert.Empty(t, args)
	})
}

func TestBuildTmpfsArgs(t *testing.T) {
	t.Run("empty", func(t *testing.T) {
		// Act
		args := buildTmpfsArgs(sandbox.RunSpec{Image: "agentic-claude"})

		// Assert
		assert.Empty(t, args)
	})

	t.Run("expands container home", func(t *testing.T) {
		// Arrange
		rs := sandbox.RunSpec{
			Image:         "agentic-copilot",
			ContainerHome: "/home/user",
			EphemeralDirs: []sandbox.EphemeralDir{{Path: "/tmp", Size: "1g"}, {Path: "$CONTAINER_HOME/.cache", Size: "1g"}},
		}

		// Act
		args := buildTmpfsArgs(rs)

		// Assert
		assert.Equal(t, []string{
			"--tmpfs=/tmp:exec,size=1g,mode=1777",
			"--tmpfs=/home/user/.cache:exec,size=1g,mode=1777",
		}, args)
	})
}

func TestBuildVolumeArgs(t *testing.T) {
	t.Run("empty", func(t *testing.T) {
		// Act
		args := buildVolumeArgs(sandbox.RunSpec{Image: "agentic-claude"})

		// Assert
		assert.Empty(t, args)
	})

	t.Run("renders each mount", func(t *testing.T) {
		// Arrange
		rs := sandbox.RunSpec{
			Image: "agentic-claude",
			Mounts: []sandbox.Mount{
				{Source: "/host", Target: "/container"},
				{Source: "/home/.agentic/data", Target: "/data", ReadOnly: true},
			},
		}

		// Act
		args := buildVolumeArgs(rs)

		// Assert
		assert.Equal(t, []string{
			"--volume=/host:/container",
			"--volume=/home/.agentic/data:/data:ro",
		}, args)
	})
}

func Test_buildPortArgs(t *testing.T) {
	for _, tc := range []struct {
		name  string
		ports []sandbox.PortMapping
		want  []string
	}{
		{
			name:  "no ports",
			ports: nil,
			want:  []string{},
		},
		{
			name: "binds each port to loopback",
			ports: []sandbox.PortMapping{
				{Host: 3000, Guest: 3000},
				{Host: 8080, Guest: 80},
			},
			want: []string{
				"--publish=127.0.0.1:3000:3000",
				"--publish=127.0.0.1:8080:80",
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			args := buildPortArgs(sandbox.RunSpec{Ports: tc.ports})

			// Assert
			assert.Equal(t, tc.want, args)
		})
	}
}

func Test_hardenedRunArgs(t *testing.T) {
	// Arrange
	helper := helperRunArgs(testUser)
	want := append(helper, "--read-only")

	// Act
	args := hardenedRunArgs(testUser)

	// Assert
	assert.Equal(t, want, args)
}

func Test_helperRunArgs(t *testing.T) {
	// Act
	args := helperRunArgs(testUser)

	// Assert
	assert.Equal(t, []string{
		"run",
		"--rm",
		"--label=" + sandbox.LabelProject + "=" + sandbox.LabelProjectVal,
		"--pids-limit=" + sandbox.DefaultLimits.PidsLimit,
		"--memory=" + sandbox.DefaultLimits.Memory,
		"--cap-drop=ALL",
		"--security-opt=no-new-privileges:true",
		"--user=1000:1000",
	}, args)
}

func Test_buildCommandArgs(t *testing.T) {
	t.Run("runs the entrypoint with the tool args", func(t *testing.T) {
		// Arrange
		rs := sandbox.RunSpec{
			Image:    "agentic-claude",
			ToolArgs: []string{"--resume"},
		}

		// Act
		args, err := buildCommandArgs(rs)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []string{
			"--entrypoint=bash",
			"agentic-claude",
			"-c",
			initScript,
			"bash",
			toolimage.EntrypointPath,
			"--resume",
		}, args)
	})

	t.Run("refuses a skipped entrypoint without a command", func(t *testing.T) {
		// Arrange
		rs := sandbox.RunSpec{
			Image:          "agentic-claude",
			SkipEntrypoint: true,
		}

		// Act
		_, err := buildCommandArgs(rs)

		// Assert
		assert.EqualError(t, err, "skipping the entrypoint needs a command")
	})
}
