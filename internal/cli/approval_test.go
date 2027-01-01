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
			name: "preset with tools",
			cred: agenticrc.Credential{
				Preset: "openrouter",
				Secret: "store:openrouter",
				Tools:  []string{"opencode"},
			},
			want: []string{"preset openrouter", "  secret store:openrouter", "  tools opencode"},
		},
		{
			name: "preset with host",
			cred: agenticrc.Credential{
				Preset: "github",
				Host:   "acme.ghe.com",
				Secret: "store:github",
			},
			want: []string{"preset github", "  host acme.ghe.com", "  secret store:github"},
		},
		{
			name: "registry login",
			cred: agenticrc.Credential{
				Preset:   "docker-registry",
				Host:     "registry.example.test",
				Username: "robot$test",
				Secret:   "store:registry",
			},
			want: []string{
				"preset docker-registry",
				"  host registry.example.test",
				"  username robot$test",
				"  secret store:registry",
			},
		},
		{
			name: "registry login that may push",
			cred: agenticrc.Credential{
				Preset:   "docker-registry",
				Host:     "registry.example.test",
				Username: "test",
				Push:     true,
				Secret:   "store:registry",
			},
			want: []string{
				"preset docker-registry",
				"  host registry.example.test",
				"  username test",
				"  push allowed",
				"  secret store:registry",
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
	for _, tc := range []struct {
		name    string
		setting agenticrc.GuardedSetting
		key     string
		want    []valueLine
	}{
		{
			name:    "set value without an approved one shows its value lines",
			setting: agenticrc.GuardedSetting{Key: "run.env", Value: []string{"A", "B"}, Effect: "example effect"},
			key:     "run.env",
			want:    []valueLine{{lineValue, "A"}, {lineValue, "B"}},
		},
		{
			name: "set value with an approved one shows a diff",
			setting: agenticrc.GuardedSetting{
				Key:      "run.env",
				Value:    []string{"A", "B"},
				Effect:   "example effect",
				Approved: []string{"A"},
			},
			key:  "run.env",
			want: []valueLine{{lineAdded, "+ B"}, {lineUnchanged, "(1 unchanged)"}},
		},
		{
			name: "tools with an approved value show the per-tool diff",
			setting: agenticrc.GuardedSetting{
				Key:      "tools",
				Value:    []agenticrc.Tool(nil),
				Effect:   "example effect",
				Approved: []agenticrc.Tool{testTool("example")},
			},
			key:  "tools (removed)",
			want: []valueLine{{lineRemoved, "- example"}},
		},
		{
			name:    "cleared value is shown as removed",
			setting: agenticrc.GuardedSetting{Key: "run.mounts", Value: []string(nil), Effect: "example effect"},
			key:     "run.mounts (removed)",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			key, effect, lines := describeSetting(tc.setting)

			// Assert
			assert.Equal(t, tc.key, key)
			assert.Equal(t, tc.setting.Effect, effect)
			assert.Equal(t, tc.want, lines)
		})
	}
}

func Test_diffValue(t *testing.T) {
	enabled := true
	disabled := false

	for _, tc := range []struct {
		name     string
		oldValue any
		newValue any
		want     []valueLine
	}{
		{
			name:     "list shows added and removed items and counts the rest",
			oldValue: []string{"a.example.test", "b.example.test", "c.example.test"},
			newValue: []string{"a.example.test", "c.example.test", "d.example.test"},
			want: []valueLine{
				{lineAdded, "+ d.example.test"},
				{lineRemoved, "- b.example.test"},
				{lineUnchanged, "(2 unchanged)"},
			},
		},
		{
			name:     "new list shows every item as added",
			oldValue: []string(nil),
			newValue: []string{"a.example.test"},
			want:     []valueLine{{lineAdded, "+ a.example.test"}},
		},
		{
			name:     "scalar shows the new and old value",
			oldValue: &disabled,
			newValue: &enabled,
			want:     []valueLine{{lineAdded, "+ true"}, {lineRemoved, "- false"}},
		},
		{
			name:     "map compares its entries",
			oldValue: map[string]string{"go": "1.26", "node": "24"},
			newValue: map[string]string{"go": "1.27", "node": "24"},
			want: []valueLine{
				{lineAdded, "+ go = 1.27"},
				{lineRemoved, "- go = 1.26"},
				{lineUnchanged, "(1 unchanged)"},
			},
		},
		{
			name:     "multi-line item indents its sub-lines under the mark",
			oldValue: []agenticrc.Credential(nil),
			newValue: []agenticrc.Credential{
				{Preset: "example", Secret: "~/.example-token"},
			},
			want: []valueLine{
				{lineAdded, "+ preset example"},
				{lineAdded, nested + nested + "secret ~/.example-token"},
			},
		},
		{
			name: "changed host and username show in full",
			oldValue: []agenticrc.Credential{
				{Preset: "docker-registry", Host: "old.example.test", Username: "old", Secret: "store:registry"},
			},
			newValue: []agenticrc.Credential{
				{Preset: "docker-registry", Host: "new.example.test", Username: "new", Secret: "store:registry"},
			},
			want: []valueLine{
				{lineAdded, "+ preset docker-registry"},
				{lineAdded, nested + nested + "host new.example.test"},
				{lineAdded, nested + nested + "username new"},
				{lineAdded, nested + nested + "secret store:registry"},
				{lineRemoved, "- preset docker-registry"},
				{lineRemoved, nested + nested + "host old.example.test"},
				{lineRemoved, nested + nested + "username old"},
				{lineRemoved, nested + nested + "secret store:registry"},
			},
		},
		{
			name:     "reordered list says the order changed",
			oldValue: []string{"a.example.test", "b.example.test"},
			newValue: []string{"b.example.test", "a.example.test"},
			want: []valueLine{
				{lineValue, "order changed"},
				{lineUnchanged, "(2 unchanged)"},
			},
		},
		{
			name:     "new order shows next to an added item",
			oldValue: []string{"a.example.test", "b.example.test"},
			newValue: []string{"b.example.test", "a.example.test", "c.example.test"},
			want: []valueLine{
				{lineAdded, "+ c.example.test"},
				{lineValue, "order changed"},
				{lineUnchanged, "(2 unchanged)"},
			},
		},
		{
			name:     "repeated item counts each copy",
			oldValue: []string{"A=1"},
			newValue: []string{"A=1", "A=1"},
			want:     []valueLine{{lineAdded, "+ A=1"}, {lineUnchanged, "(1 unchanged)"}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			lines := diffValue(tc.oldValue, tc.newValue)

			// Assert
			assert.Equal(t, tc.want, lines)
		})
	}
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
			name: "marketplace shows its plugins",
			value: agenticrc.Marketplace{
				Name:    "example",
				URL:     "https://example.test/plugins.git",
				Tools:   []string{"claude", "codex"},
				Plugins: []string{"dev", "lint"},
			},
			want: []string{"example https://example.test/plugins.git (tools claude, codex) (plugins dev, lint)"},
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

func Test_settingKeys(t *testing.T) {
	// Arrange
	settings := []agenticrc.GuardedSetting{{Key: "root"}, {Key: "run.env"}}

	// Act
	keys := settingKeys(settings)

	// Assert
	assert.Equal(t, "root, run.env", keys)
}
