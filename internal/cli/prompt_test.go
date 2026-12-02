package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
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

func Test_ttyPrompter_OfferToolUpdate(t *testing.T) {
	for _, tc := range []struct {
		name     string
		terminal bool
		want     bool
		wantLog  string
	}{
		{
			name:    "no tty prints one-liner and declines",
			wantLog: "agentic: claude update available: 1.3.0 (current: 1.2.3) - run: agentic update claude\n",
		},
		{
			name:     "tty answers y accepts",
			terminal: true,
			want:     true,
			wantLog:  "agentic: claude update available: 1.3.0 (current: 1.2.3) - update now? [y/N] ",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			iostreamstest.StubIn(t, "y\n")
			logs := iostreamstest.StubErr(t)

			// Act
			result := ttyPrompter{terminal: tc.terminal}.OfferToolUpdate("claude", "1.2.3", "1.3.0")

			// Assert
			assert.Equal(t, tc.want, result)
			assert.Equal(t, tc.wantLog, logs.String())
		})
	}
}

func Test_ttyPrompter_ConfirmCachePrune(t *testing.T) {
	for _, tc := range []struct {
		name     string
		terminal bool
		want     bool
		wantLog  string
	}{
		{
			name:    "no tty keeps the cache and suggests force",
			wantLog: "agentic: kept the build cache - run: agentic prune --force to clear it\n",
		},
		{
			name:     "tty answers y accepts",
			terminal: true,
			want:     true,
			wantLog:  "agentic: clear Docker's unused build cache, including builds outside agentic? [y/N] ",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			iostreamstest.StubIn(t, "y\n")
			logs := iostreamstest.StubErr(t)

			// Act
			result := ttyPrompter{terminal: tc.terminal}.ConfirmCachePrune()

			// Assert
			assert.Equal(t, tc.want, result)
			assert.Equal(t, tc.wantLog, logs.String())
		})
	}
}

func Test_ttyPrompter_ConfirmSecretPrune(t *testing.T) {
	for _, tc := range []struct {
		name     string
		terminal bool
		want     bool
		wantLog  string
	}{
		{
			name: "no tty refuses",
		},
		{
			name:     "tty answers y accepts",
			terminal: true,
			want:     true,
			wantLog:  "agentic: remove every stored secret? [y/N] ",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			iostreamstest.StubIn(t, "y\n")
			logs := iostreamstest.StubErr(t)

			// Act
			result := ttyPrompter{terminal: tc.terminal}.ConfirmSecretPrune()

			// Assert
			assert.Equal(t, tc.want, result)
			assert.Equal(t, tc.wantLog, logs.String())
		})
	}
}

func Test_ttyPrompter_OfferUpgrade(t *testing.T) {
	for _, tc := range []struct {
		name     string
		terminal bool
		want     bool
		wantLog  string
	}{
		{
			name:    "no tty prints one-liner and declines",
			wantLog: "agentic: new release available: v1.1.0 (current: v1.0.0) - run: agentic upgrade\n",
		},
		{
			name:     "tty answers y accepts",
			terminal: true,
			want:     true,
			wantLog:  "agentic: new release available: v1.1.0 (current: v1.0.0) - update now? [y/N] ",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			iostreamstest.StubIn(t, "y\n")
			logs := iostreamstest.StubErr(t)

			// Act
			result := ttyPrompter{terminal: tc.terminal}.OfferUpgrade("v1.0.0", "v1.1.0")

			// Assert
			assert.Equal(t, tc.want, result)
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
