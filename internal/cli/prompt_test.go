package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams/iostreamstest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_ttyPrompter_TrustDir(t *testing.T) {
	t.Run("no tty returns hint to pass --trust-dir", func(t *testing.T) {
		// Act
		err := ttyPrompter{}.TrustDir("/example.test/project")

		// Assert
		require.Error(t, err)
		assert.Contains(t, err.Error(), "--trust-dir")
	})

	t.Run("tty answers y approves", func(t *testing.T) {
		// Arrange
		iostreamstest.StubIn(t, "y\n")
		logs := iostreamstest.StubErr(t)

		// Act
		err := ttyPrompter{terminal: true}.TrustDir("/example.test/project")

		// Assert
		require.NoError(t, err)
		assert.Contains(t, logs.String(), "trust directory /example.test/project? [y/N]")
	})

	t.Run("tty answers n refuses", func(t *testing.T) {
		// Arrange
		iostreamstest.StubIn(t, "n\n")
		iostreamstest.StubErr(t)

		// Act
		err := ttyPrompter{terminal: true}.TrustDir("/example.test/project")

		// Assert
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not trusted")
	})
}

func Test_describeDir(t *testing.T) {
	t.Run("plain dir is shown as is", func(t *testing.T) {
		// Arrange
		dir := t.TempDir()

		// Act
		got := describeDir(dir)

		// Assert
		assert.Equal(t, dir, got)
	})

	t.Run("symlinked dir shows where it leads", func(t *testing.T) {
		// Arrange
		if runtime.GOOS == "windows" {
			t.Skip("symlinks need privileges on windows")
		}
		resolved, err := filepath.EvalSymlinks(t.TempDir())
		require.NoError(t, err)
		link := filepath.Join(t.TempDir(), "sub")
		require.NoError(t, os.Symlink(resolved, link))

		// Act
		got := describeDir(link)

		// Assert
		assert.Equal(t, link+" (-> "+resolved+")", got)
	})
}

func Test_ttyPrompter_ApproveSettings(t *testing.T) {
	layer := agenticrc.Layer{Path: "/example.test/.agenticrc.toml", Config: &agenticrc.Config{}}
	changed := []agenticrc.GuardedSetting{{Key: "run.mounts", Value: []string{"~/.example:/x:rw"}}}

	t.Run("no tty names the changed keys and hints to run interactively", func(t *testing.T) {
		// Act
		err := ttyPrompter{}.ApproveSettings(layer, changed)

		// Assert
		require.Error(t, err)
		assert.Contains(t, err.Error(), "(run.mounts); run interactively")
	})

	t.Run("tty answers y lists the settings and their diffs and approves", func(t *testing.T) {
		// Arrange
		iostreamstest.StubIn(t, "y\n")
		logs := iostreamstest.StubErr(t)
		settings := []agenticrc.GuardedSetting{
			{Key: "run.mounts", Value: []string{"~/.example:/x:rw"}, Effect: "example mounts effect"},
			{Key: "run.env", Value: []string(nil), Effect: "example env effect"},
			{
				Key:      "run.proxy.allowed_hosts",
				Value:    []string{"a.example.test", "c.example.test"},
				Effect:   "example hosts effect",
				Approved: []string{"a.example.test", "b.example.test"},
			},
		}

		// Act
		err := ttyPrompter{terminal: true}.ApproveSettings(layer, settings)

		// Assert
		require.NoError(t, err)
		want := "agentic: /example.test/.agenticrc.toml has changed settings that reach outside the container.\n" +
			"agentic: the agent can edit this file - approve only changes you made.\n" +
			"\n" +
			"=> run.mounts - example mounts effect\n" +
			"     ~/.example:/x:rw\n" +
			"\n" +
			"=> run.env (removed) - example env effect\n" +
			"\n" +
			"=> run.proxy.allowed_hosts - example hosts effect\n" +
			"     + c.example.test\n" +
			"     - b.example.test\n" +
			"     (1 unchanged)\n" +
			"\n" +
			"agentic: apply these settings? [y/N] "
		assert.Equal(t, want, logs.String())
	})

	t.Run("warns about a tool name in use above the settings", func(t *testing.T) {
		// Arrange
		iostreamstest.StubIn(t, "y\n")
		logs := iostreamstest.StubErr(t)
		home := t.TempDir()
		require.NoError(t, os.MkdirAll(filepath.Join(home, tools.ToolsDirName, "example"), 0o700))
		setting := agenticrc.GuardedSetting{
			Key:    "tools",
			Value:  []agenticrc.Tool{testTool("example")},
			Effect: "example effect",
		}
		prompter := ttyPrompter{terminal: true, home: home}

		// Act
		err := prompter.ApproveSettings(layer, []agenticrc.GuardedSetting{setting})

		// Assert
		require.NoError(t, err)
		assert.Contains(t, logs.String(), "approve only changes you made.\n"+
			"agentic: warning: example gets the data saved by the example you used before, logins included\n"+
			"\n"+
			"=> tools - example effect\n")
	})

	t.Run("tty answers n refuses", func(t *testing.T) {
		// Arrange
		iostreamstest.StubIn(t, "n\n")
		iostreamstest.StubErr(t)

		// Act
		err := ttyPrompter{terminal: true}.ApproveSettings(layer, changed)

		// Assert
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not approved")
	})
}

func Test_ttyPrompter_yesNo(t *testing.T) {
	for _, tc := range []struct {
		name     string
		terminal bool
		ask      func(ttyPrompter) bool
		wantLog  string
	}{
		{
			name:     "tool update asks on a tty",
			terminal: true,
			ask:      func(p ttyPrompter) bool { return p.OfferToolUpdate("claude", "1.2.3", "1.3.0") },
			wantLog:  "agentic: claude update available: 1.3.0 (current: 1.2.3) - update now? [y/N] ",
		},
		{
			name:    "tool update suggests the command without a tty",
			ask:     func(p ttyPrompter) bool { return p.OfferToolUpdate("claude", "1.2.3", "1.3.0") },
			wantLog: "agentic: claude update available: 1.3.0 (current: 1.2.3) - run: agentic update claude\n",
		},
		{
			name:     "upgrade asks on a tty",
			terminal: true,
			ask:      func(p ttyPrompter) bool { return p.OfferUpgrade("v1.0.0", "v1.1.0") },
			wantLog:  "agentic: new release available: v1.1.0 (current: v1.0.0) - update now? [y/N] ",
		},
		{
			name:    "upgrade suggests the command without a tty",
			ask:     func(p ttyPrompter) bool { return p.OfferUpgrade("v1.0.0", "v1.1.0") },
			wantLog: "agentic: new release available: v1.1.0 (current: v1.0.0) - run: agentic upgrade\n",
		},
		{
			name:     "aqua update asks on a tty",
			terminal: true,
			ask:      ttyPrompter.ConfirmAquaUpdate,
			wantLog:  "agentic: write these updates? [y/N] ",
		},
		{
			name:    "aqua update suggests --yes without a tty",
			ask:     ttyPrompter.ConfirmAquaUpdate,
			wantLog: "agentic: wrote nothing - run: agentic aqua update --yes to write the updates\n",
		},
		{
			name:     "cache prune asks on a tty",
			terminal: true,
			ask:      ttyPrompter.ConfirmCachePrune,
			wantLog:  "agentic: clear Docker's unused build cache, including builds outside agentic? [y/N] ",
		},
		{
			name:    "cache prune suggests --force without a tty",
			ask:     ttyPrompter.ConfirmCachePrune,
			wantLog: "agentic: kept the build cache - run: agentic prune --force to clear it\n",
		},
		{
			name:     "data remove asks on a tty",
			terminal: true,
			ask:      func(p ttyPrompter) bool { return p.ConfirmDataRemove([]string{"claude", "example"}) },
			wantLog:  "agentic: remove the data of claude, example, including logins and sessions? [y/N] ",
		},
		{
			name:    "data remove suggests --force without a tty",
			ask:     func(p ttyPrompter) bool { return p.ConfirmDataRemove([]string{"claude"}) },
			wantLog: "agentic: removed nothing - run with --force to remove the data\n",
		},
		{
			name:     "secret replace asks on a tty",
			terminal: true,
			ask:      func(p ttyPrompter) bool { return p.ConfirmSecretReplace("EXAMPLE_TOKEN") },
			wantLog:  "agentic: secret EXAMPLE_TOKEN exists - replace it? [y/N] ",
		},
		{
			name: "secret replace refuses silently without a tty",
			ask:  func(p ttyPrompter) bool { return p.ConfirmSecretReplace("EXAMPLE_TOKEN") },
		},
		{
			name:     "secret prune asks on a tty",
			terminal: true,
			ask:      ttyPrompter.ConfirmSecretPrune,
			wantLog:  "agentic: remove every stored secret? [y/N] ",
		},
		{
			name: "secret prune refuses silently without a tty",
			ask:  ttyPrompter.ConfirmSecretPrune,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			iostreamstest.StubIn(t, "y\n")
			logs := iostreamstest.StubErr(t)

			// Act
			result := tc.ask(ttyPrompter{terminal: tc.terminal})

			// Assert
			assert.Equal(t, tc.terminal, result, "only a tty answer of y accepts")
			assert.Equal(t, tc.wantLog, logs.String())
		})
	}
}

func Test_confirmed(t *testing.T) {
	t.Run("leaves the next line for the next prompt", func(t *testing.T) {
		// Arrange
		iostreamstest.StubIn(t, "y\nn\n")

		// Act
		first := confirmed()
		second := confirmed()

		// Assert
		assert.True(t, first)
		assert.False(t, second)
	})

	for _, tc := range []struct {
		name  string
		input string
		want  bool
	}{
		{name: "accepts uppercase and surrounding spaces", input: "  Y \n", want: true},
		{name: "accepts eof without newline", input: "y", want: true},
		{name: "declines empty input", input: ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			iostreamstest.StubIn(t, tc.input)

			// Act
			result := confirmed()

			// Assert
			assert.Equal(t, tc.want, result)
		})
	}
}
