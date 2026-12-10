package tools

import (
	"slices"
	"strings"
	"testing"

	df "github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_buildToolStage(t *testing.T) {
	// Arrange
	b := BuildConfig{
		Install: Install{
			URL:      "https://example.test/install.sh",
			Checksum: "test-checksum",
		},
		AptPackages:    []string{"ripgrep"},
		HomeDirs:       []string{".example"},
		Env:            []Env{{Key: "EXAMPLE_NO_UPDATE", Value: "1"}},
		VersionCommand: "example --version",
	}

	// Act
	result := renderStage(buildToolStage("example", "base", b, ImageInfo{}))

	// Assert - every step, in order
	rest := result
	for _, step := range []string{
		"FROM base AS tool",
		"SHELL",
		"ARG HOST_UID",
		"ripgrep",
		"/usr/local/bin/entrypoint.sh",
		"bash /tmp/example_install.sh",
		"USER example",
		"RUN mkdir -p /home/example/.example",
		"ENV EXAMPLE_NO_UPDATE=1",
		"WORKDIR",
		"LABEL",
		"ENTRYPOINT",
	} {
		i := strings.Index(rest, step)
		require.GreaterOrEqual(t, i, 0, "%q missing or out of order", step)
		rest = rest[i:]
	}
}

func Test_aptInstructions(t *testing.T) {
	for _, tc := range []struct {
		name string
		pkgs []string
		want []df.Instruction
	}{
		{name: "none without packages"},
		{
			name: "installs the packages",
			pkgs: []string{"ripgrep"},
			want: []df.Instruction{aptInstallRun([]string{"ripgrep"})},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			result := aptInstructions(tc.pkgs)

			// Assert
			assert.Equal(t, tc.want, result)
		})
	}
}

func Test_userInstall(t *testing.T) {
	in := Install{
		URL:      "https://example.test/install.sh",
		Checksum: "test-checksum",
	}
	path := df.Env{Key: "PATH", Value: "/home/example/bin:${PATH}"}
	install := installInstructions("example", in)
	version := versionCheckScript("example", "example --version")
	user := df.User{Name: "example"}

	for _, tc := range []struct {
		name   string
		asUser bool
		want   []df.Instruction
	}{
		{
			name: "installs as root, then switches to the tool user",
			want: slices.Concat([]df.Instruction{path}, install, []df.Instruction{version, user}),
		},
		{
			name:   "switches to the tool user before the install",
			asUser: true,
			want:   slices.Concat([]df.Instruction{user, path}, install, []df.Instruction{version}),
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			b := BuildConfig{
				Install:        in,
				PathDirs:       []string{"/home/example/bin"},
				VersionCommand: "example --version",
			}
			b.Install.AsUser = tc.asUser

			// Act
			result := userInstall("example", b)

			// Assert
			assert.Equal(t, tc.want, result)
		})
	}
}

func Test_pathInstructions(t *testing.T) {
	// Act
	result := pathInstructions([]string{"/opt/a", "/opt/b"})

	// Assert
	want := []df.Instruction{
		df.Env{Key: "PATH", Value: "/opt/a:${PATH}"},
		df.Env{Key: "PATH", Value: "/opt/b:${PATH}"},
	}
	assert.Equal(t, want, result)
}

func Test_envInstructions(t *testing.T) {
	// Act
	result := envInstructions("/home/example", []Env{{Key: "EXAMPLE_NO_UPDATE", Value: "1"}})

	// Assert - the tool home first
	want := []df.Instruction{
		df.Env{Key: sandbox.ToolHomeEnv, Value: "/home/example"},
		df.Env{Key: "EXAMPLE_NO_UPDATE", Value: "1"},
	}
	assert.Equal(t, want, result)
}

func Test_installInstructions(t *testing.T) {
	// Arrange
	in := Install{
		URL:      "https://example.test/install.sh",
		Checksum: "test-checksum",
	}

	// Act
	result := installInstructions("example", in)

	// Assert - the ARGs, then the RUN
	args := installArgs("example", in)
	run := installScriptRun("example", in)
	want := append(args, run)
	assert.Equal(t, want, result)
}

func Test_installArgs(t *testing.T) {
	// Arrange
	in := Install{
		Checksum:  "test-checksum",
		BuildArgs: []Env{{Key: "EXAMPLE_MODE", Value: "1"}},
	}

	// Act
	result := installArgs("example", in)

	// Assert - the checksum first
	want := []df.Instruction{
		df.Arg{Key: "EXAMPLE_INSTALL_CHECKSUM", Default: "test-checksum"},
		df.Arg{Key: "EXAMPLE_MODE", Default: "1"},
	}
	assert.Equal(t, want, result)
}

func Test_homeDirsInstructions(t *testing.T) {
	for _, tc := range []struct {
		name string
		dirs []string
		want []df.Instruction
	}{
		{name: "none without dirs"},
		{
			name: "creates the dirs in home",
			dirs: []string{".example", ".config/example"},
			want: []df.Instruction{
				df.Run{Command: "mkdir -p /home/example/.example /home/example/.config/example"},
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			result := homeDirsInstructions("/home/example", tc.dirs)

			// Assert
			assert.Equal(t, tc.want, result)
		})
	}
}
