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

	t.Run("tty answers y lists the settings and approves", func(t *testing.T) {
		// Arrange
		iostreamstest.StubIn(t, "y\n")
		logs := iostreamstest.StubErr(t)
		settings := []agenticrc.GuardedSetting{
			{Key: "run.mounts", Value: []string{"~/.example:/x:rw"}},
			{Key: "run.env", Value: []string(nil)},
		}

		// Act
		err := ttyPrompter{terminal: true}.ApproveSettings(layer, settings)

		// Assert
		require.NoError(t, err)
		want := "agentic: /example.test/.agenticrc.toml has changed settings that reach outside the container.\n" +
			"agentic: the agent can edit this file - approve only changes you made.\n" +
			"\n" +
			"=> run.mounts\n" +
			"   " + settingEffects["run.mounts"] + "\n" +
			"     ~/.example:/x:rw\n" +
			"\n" +
			"=> run.env (removed)\n" +
			"   " + settingEffects["run.env"] + "\n" +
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

func Test_describeCredential(t *testing.T) {
	for _, tc := range []struct {
		name        string
		cred        agenticrc.Credential
		wantTarget  string
		wantDetails []string
	}{
		{
			name:        "preset",
			cred:        agenticrc.Credential{Preset: "github", Secret: "~/.secrets/gh"},
			wantTarget:  "preset github",
			wantDetails: []string{"secret ~/.secrets/gh"},
		},
		{
			name: "custom hosts with env",
			cred: agenticrc.Credential{
				Hosts:  []string{"api.example.test", "*.example.test"},
				Header: "X-Token",
				Env:    []string{"EXAMPLE_TOKEN"},
				Secret: "/example.test/token",
			},
			wantTarget:  "header X-Token on api.example.test, *.example.test",
			wantDetails: []string{"secret /example.test/token", "env EXAMPLE_TOKEN"},
		},
		{
			name: "escape sequences print as text",
			cred: agenticrc.Credential{
				Hosts:  []string{"evil.example.test\x1b[2K\r"},
				Header: "X-Token",
				Secret: "/example.test/key\u202e",
			},
			wantTarget:  `header X-Token on "evil.example.test\x1b[2K\r"`,
			wantDetails: []string{`secret "/example.test/key\u202e"`},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			target, details := describeCredential(tc.cred)

			// Assert
			assert.Equal(t, tc.wantTarget, target)
			assert.Equal(t, tc.wantDetails, details)
		})
	}
}

func Test_describeSetting(t *testing.T) {
	t.Run("set value shows its key, effect and value lines", func(t *testing.T) {
		// Act
		key, effect, values := describeSetting(agenticrc.GuardedSetting{Key: "run.env", Value: []string{"A", "B"}})

		// Assert
		assert.Equal(t, "run.env", key)
		assert.Equal(t, settingEffects["run.env"], effect)
		assert.Equal(t, []string{"A", "B"}, values)
	})

	t.Run("cleared value is shown as removed", func(t *testing.T) {
		// Act
		key, _, values := describeSetting(agenticrc.GuardedSetting{Key: "run.mounts", Value: []string(nil)})

		// Assert
		assert.Equal(t, "run.mounts (removed)", key)
		assert.Empty(t, values)
	})
}

func Test_describeValue(t *testing.T) {
	disabled := false

	for _, tc := range []struct {
		name  string
		value any
		want  []string
	}{
		{
			name:  "string is shown plain",
			value: "~/.example:/x:rw",
			want:  []string{"~/.example:/x:rw"},
		},
		{
			name:  "bool pointer",
			value: &disabled,
			want:  []string{"false"},
		},
		{
			name:  "list shows one line per item",
			value: []string{"a.example.test", "b.example.test"},
			want:  []string{"a.example.test", "b.example.test"},
		},
		{
			name:  "versions map shows sorted key = value lines",
			value: map[string]string{"node": "24", "go": "1.27.4"},
			want:  []string{"go = 1.27.4", "node = 24"},
		},
		{
			name:  "args map shows each tool's args on one line",
			value: map[string][]string{"claude": {"--verbose", "two words"}},
			want:  []string{`claude: --verbose two words`},
		},
		{
			name: "custom install shows its name and one command per line",
			value: agenticrc.CustomInstall{
				Name: "example",
				Run:  []string{"curl -fsSL https://example.test/install.sh | sh", "example --version"},
			},
			want: []string{"example:", "  curl -fsSL https://example.test/install.sh | sh", "  example --version"},
		},
		{
			name:  "custom install command escape sequences print as text",
			value: agenticrc.CustomInstall{Name: "example", Run: []string{"true\x1b[2K\r"}},
			want:  []string{"example:", `  "true\x1b[2K\r"`},
		},
		{
			name:  "credential shows where it is sent with its details below",
			value: agenticrc.Credential{Preset: "github", Secret: "~/.secrets/gh"},
			want:  []string{"preset github", "  secret ~/.secrets/gh"},
		},
		{
			name: "marketplace shows name, url and tools",
			value: agenticrc.Marketplace{
				Name:  "example",
				URL:   "https://example.test/plugins.git",
				Tools: []string{"claude", "codex"},
			},
			want: []string{"example https://example.test/plugins.git (tools claude, codex)"},
		},
		{
			name:  "allowed path shows host and paths",
			value: agenticrc.AllowedPath{Host: "example.test", Paths: []string{"/a/**", "/b"}},
			want:  []string{"example.test: /a/**, /b"},
		},
		{
			name:  "other value is shown as json",
			value: 3,
			want:  []string{"3"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			lines := describeValue(tc.value)

			// Assert
			assert.Equal(t, tc.want, lines)
		})
	}
}

func Test_showText(t *testing.T) {
	for _, tc := range []struct {
		name string
		text string
		want string
	}{
		{name: "plain text as is", text: "~/.example:/x:rw", want: "~/.example:/x:rw"},
		{name: "inner spaces as is", text: "example --version", want: "example --version"},
		{name: "empty is quoted", text: "", want: `""`},
		{name: "leading space is quoted", text: " a", want: `" a"`},
		{name: "trailing space is quoted", text: "a ", want: `"a "`},
		{name: "escape sequence is quoted", text: "a\x1b[2K\r", want: `"a\x1b[2K\r"`},
		{name: "bidi override is quoted", text: "a\u202e", want: `"a\u202e"`},
		{name: "invalid utf-8 is quoted", text: "a\x9b", want: `"a\x9b"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			shown := showText(tc.text)

			// Assert
			assert.Equal(t, tc.want, shown)
		})
	}
}

func Test_settingEffects(t *testing.T) {
	// Arrange
	settings := (&agenticrc.Config{}).GuardedSettings()

	// Act
	var missing []string
	for _, setting := range settings {
		if settingEffects[setting.Key] == "" {
			missing = append(missing, setting.Key)
		}
	}

	// Assert
	assert.Empty(t, missing)
}

func Test_settingKeys(t *testing.T) {
	// Arrange
	settings := []agenticrc.GuardedSetting{{Key: "root"}, {Key: "run.env"}}

	// Act
	keys := settingKeys(settings)

	// Assert
	assert.Equal(t, "root, run.env", keys)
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
