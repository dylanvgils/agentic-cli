package cli

import (
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/stretchr/testify/assert"
)

func Test_describeCredential(t *testing.T) {
	for _, tc := range []struct {
		name string
		cred agenticrc.Credential
		want []string
	}{
		{
			name: "preset",
			cred: agenticrc.Credential{Preset: "github", Secret: "~/.secrets/gh"},
			want: []string{"preset github", "  secret ~/.secrets/gh"},
		},
		{
			name: "custom hosts with env",
			cred: agenticrc.Credential{
				Hosts:  []string{"api.example.test", "*.example.test"},
				Header: "X-Token",
				Env:    []string{"EXAMPLE_TOKEN"},
				Secret: "/example.test/token",
			},
			want: []string{
				"header X-Token on api.example.test, *.example.test",
				"  secret /example.test/token",
				"  env EXAMPLE_TOKEN",
			},
		},
		{
			name: "escape sequences print as text",
			cred: agenticrc.Credential{
				Hosts:  []string{"evil.example.test\x1b[2K\r"},
				Header: "X-Token",
				Secret: "/example.test/key\u202e",
			},
			want: []string{
				`header X-Token on "evil.example.test\x1b[2K\r"`,
				`  secret "/example.test/key\u202e"`,
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			lines := describeCredential(tc.cred)

			// Assert
			assert.Equal(t, tc.want, lines)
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
