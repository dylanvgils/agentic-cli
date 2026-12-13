package toolimage

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/image/buildsteps"
	df "github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
	"github.com/dylanvgils/agentic-cli/internal/image/layers"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_buildToolStage(t *testing.T) {
	// Arrange
	build := tools.Build{
		Install: tools.Install{
			URL:      "https://example.test/install.sh",
			Checksum: "test-checksum",
		},
		AptPackages:    []string{"ripgrep"},
		HomeDirs:       []string{".example"},
		Env:            []tools.Env{{Key: "EXAMPLE_NO_UPDATE", Value: "1"}},
		VersionCommand: "example --version",
	}

	// Act
	result := renderStage(buildToolStage(tools.Tool{Name: "example", Build: build}, "base", nil))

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
		"LABEL " + ProxyTrustLabel + "=true",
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
			want: []df.Instruction{buildsteps.AptInstallRun([]string{"ripgrep"})},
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
	in := tools.Install{
		URL:      "https://example.test/install.sh",
		Checksum: "test-checksum",
	}
	path := df.Env{Key: "PATH", Value: "/home/example/bin:${PATH}"}
	install := installInstructions("example", in)
	version := buildsteps.VersionCheckScript("example", "example --version")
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
			build := tools.Build{
				Install:        in,
				PathDirs:       []string{"/home/example/bin"},
				VersionCommand: "example --version",
			}
			build.Install.AsUser = tc.asUser

			// Act
			result := userInstall("example", build)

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
	result := envInstructions("/home/example", []tools.Env{{Key: "EXAMPLE_NO_UPDATE", Value: "1"}})

	// Assert - the tool home first
	want := []df.Instruction{
		df.Env{Key: sandbox.ToolHomeEnv, Value: "/home/example"},
		df.Env{Key: "EXAMPLE_NO_UPDATE", Value: "1"},
	}
	assert.Equal(t, want, result)
}

func Test_installInstructions(t *testing.T) {
	// Arrange
	in := tools.Install{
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
	in := tools.Install{
		Checksum:  "test-checksum",
		BuildArgs: []tools.Env{{Key: "EXAMPLE_MODE", Value: "1"}},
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

func Test_installScriptRun(t *testing.T) {
	// installs puts a fake tool in $BIN, which runInstall puts on PATH.
	const installs = `printf '#!/bin/sh\n' > "$BIN/agentic_unit_test" && chmod +x "$BIN/agentic_unit_test" && echo installed`

	// runInstall runs the rendered RUN without comment lines, as Docker does.
	runInstall := func(t *testing.T, script, checksum, skip string, after ...string) (string, error) {
		t.Helper()
		src := filepath.Join(t.TempDir(), "install.sh")
		require.NoError(t, os.WriteFile(src, []byte(script), 0o600))
		t.Cleanup(func() { _ = os.Remove("/tmp/agentic_unit_test_install.sh") })
		install := tools.Install{
			URL:   "file://" + src,
			After: after,
		}
		run := installScriptRun("agentic_unit_test", install)

		var lines []string
		for _, line := range strings.Split(strings.TrimPrefix(run.Render(), "RUN "), "\n") {
			if !strings.HasPrefix(strings.TrimSpace(line), "#") {
				lines = append(lines, line)
			}
		}
		bin := t.TempDir()
		cmd := exec.Command("bash", "-o", "pipefail", "-c", strings.Join(lines, "\n"))
		cmd.Env = append(
			os.Environ(),
			"BIN="+bin,
			"PATH="+bin+":"+os.Getenv("PATH"),
			"AGENTIC_UNIT_TEST_INSTALL_CHECKSUM="+checksum,
			"SKIP_INSTALL_CHECKSUM="+skip,
		)
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	sum := func(script string) string {
		digest := sha256.Sum256([]byte(script))
		return hex.EncodeToString(digest[:])
	}

	t.Run("runs a script that matches the checksum", func(t *testing.T) {
		// Act
		out, err := runInstall(t, installs, sum(installs), "false")

		// Assert
		require.NoError(t, err)
		assert.Contains(t, out, "checksum verified OK")
		assert.Contains(t, out, "installed")
	})

	t.Run("fails without running a script that does not match the checksum", func(t *testing.T) {
		// Act
		out, err := runInstall(t, installs, sum("other"), "false")

		// Assert
		require.Error(t, err)
		assert.NotContains(t, out, "installed")
	})

	for _, tc := range []struct {
		name   string
		script string
	}{
		{
			name:   "fails when the install script fails",
			script: "exit 3",
		},
		{
			name:   "fails when the install leaves no tool on PATH",
			script: "echo installed",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			_, err := runInstall(t, tc.script, sum(tc.script), "false")

			// Assert
			require.Error(t, err)
		})
	}

	t.Run("runs the after steps before the PATH check", func(t *testing.T) {
		// Arrange
		script := "true"

		// Act - installs is the After step
		_, err := runInstall(t, script, sum(script), "false", installs)

		// Assert
		require.NoError(t, err)
	})

	t.Run("runs the script unverified when the checksum is skipped", func(t *testing.T) {
		// Act
		out, err := runInstall(t, installs, sum("other"), "true")

		// Assert
		require.NoError(t, err)
		assert.Contains(t, out, "skipping agentic_unit_test install script checksum verification")
		assert.Contains(t, out, "installed")
	})
}

func Test_lineBlocks(t *testing.T) {
	// Act
	result := lineBlocks([]string{"mv a b", "rm -rf c"})

	// Assert
	want := []df.Block{
		{Lines: []string{"mv a b"}},
		{Lines: []string{"rm -rf c"}},
	}
	assert.Equal(t, want, result)
}

func Test_createContainerUser(t *testing.T) {
	// Act
	result := df.File{Stages: []df.Stage{
		df.NewStage(df.From{Image: "scratch"}).Add(createContainerUser("myuser")...).Build(),
	}}.Render()

	// Assert
	assert.Contains(t, result, "ARG HOST_UID=1000")
	assert.Contains(t, result, "ARG HOST_GID=1000")
	assert.Contains(t, result, "groupadd -g ${HOST_GID} --non-unique myuser")
	assert.Contains(t, result, "useradd -l -u ${HOST_UID} -g ${HOST_GID} -m -s /bin/bash --non-unique myuser")
	assert.Contains(t, result, "getent passwd ${HOST_UID}")
	assert.Contains(t, result, `"myuser"`)
}

func Test_toolEntrypoint(t *testing.T) {
	// Arrange
	extras := []layers.Layer{
		{Name: "test-a", Entrypoint: []df.Block{{Lines: []string{"echo test-a"}}}},
		{Name: "test-b"},
		{Name: "test-c", Entrypoint: []df.Block{{Lines: []string{"echo test-c"}}}},
	}

	// Act
	entrypoint := toolEntrypoint("example", "", extras)

	// Assert - the extras' blocks in order, before exec
	assert.Equal(t, []df.Block{
		entrypointHeader(),
		{Lines: []string{"echo test-a"}},
		{Lines: []string{"echo test-c"}},
		{Lines: []string{`exec example "$@"`}},
	}, entrypoint.Blocks)
}
