package agenticrc

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc/agenticrctest"
	"github.com/stretchr/testify/assert"
)

func TestConfig_GuardedSettings(t *testing.T) {
	t.Run("returns each guarded key with its value", func(t *testing.T) {
		// Arrange
		disabled := false
		rc := &Config{}
		rc.Run.Mounts = []string{"~/.example:/x:rw"}
		rc.Run.Runtime = "microsandbox"
		rc.Run.Args = map[string][]string{"copilot": {"--example"}}
		rc.Run.AllowedTools = []string{"claude"}
		rc.Run.Proxy.Enabled = &disabled
		rc.Run.Proxy.Backend = BackendAgentic
		rc.Run.Proxy.Credentials = []Credential{{Preset: "example", Secret: "/example.test/key"}}

		// Act
		settings := rc.GuardedSettings()
		compared := withoutEffects(settings)

		// Assert
		assert.Contains(t, compared, GuardedSetting{Key: "run.mounts", Value: []string{"~/.example:/x:rw"}, Phase: PhaseRun})
		assert.Contains(t, compared, GuardedSetting{Key: "run.runtime", Value: "microsandbox", Phase: PhaseRun})
		assert.Contains(t, compared, GuardedSetting{Key: "run.args", Value: rc.Run.Args, Phase: PhaseRun})
		assert.Contains(t, compared, GuardedSetting{Key: "run.allowed_tools", Value: ToolList{"claude"}, Phase: PhaseAny})
		assert.Contains(t, compared, GuardedSetting{Key: "run.proxy.enabled", Value: &disabled, Phase: PhaseRun})
		assert.Contains(t, compared, GuardedSetting{Key: "run.proxy.backend", Value: BackendAgentic, Phase: PhaseRun})
		assert.Contains(t, compared, GuardedSetting{
			Key:   CredentialsSetting,
			Value: rc.Run.Proxy.Credentials,
			Phase: PhaseRun,
		})
	})

	t.Run("classifies every config key as guarded or deliberately unguarded", func(t *testing.T) {
		// Arrange
		// These stay inside the container or only shape the image, so changing them needs no approval
		unguarded := []string{
			// Resource limits only shrink what the container gets
			"run.pids_limit",
			"run.cpus",
			"run.memory",
			"run.dind.pids_limit",
			"run.dind.cpus",
			"run.dind.memory",
			// Host-side behaviour that grants nothing
			"run.check_updates",
			"run.instructions.enabled",
			"run.instructions.custom",
			// Only hides the project's own dirs behind volumes agentic names
			"run.sandbox_dirs",
			"run.sandbox_dirs_storage",
			// Only points tools at agentic's proxy
			"run.proxy.integrations",
		}

		// Act
		settings := (&Config{}).GuardedSettings()

		// Assert
		var classified []string
		for _, s := range settings {
			classified = append(classified, s.Key)
		}
		classified = append(classified, unguarded...)
		assert.ElementsMatch(t, agenticrctest.Keys[Config](), classified,
			"a new config key must be added to Config.GuardedSettings if it reaches past the container, else to unguarded here")
	})

	t.Run("every setting has a phase, build keys the build one", func(t *testing.T) {
		// Act
		settings := (&Config{}).GuardedSettings()

		// Assert
		for _, s := range settings {
			if strings.HasPrefix(s.Key, "build.") {
				assert.Equal(t, PhaseBuild, s.Phase, s.Key)
			} else {
				assert.True(t, s.ReadBy(PhaseRun), "%s needs a phase that includes run", s.Key)
			}
		}
	})

	t.Run("a build needs the project's tools approved", func(t *testing.T) {
		// Arrange
		layer := Layer{Config: &Config{Tools: []Tool{validTool()}}}

		// Act
		changed := layer.ChangedSettings(nil, PhaseBuild)

		// Assert
		if assert.Len(t, changed, 1) {
			assert.Equal(t, "tools", changed[0].Key)
		}
	})

	t.Run("every setting has an effect", func(t *testing.T) {
		// Act
		settings := (&Config{}).GuardedSettings()

		// Assert
		var missing []string
		for _, s := range settings {
			if s.Effect == "" {
				missing = append(missing, s.Key)
			}
		}
		assert.Empty(t, missing)
	})
}

func Test_GuardedSetting_IsSet(t *testing.T) {
	disabled := false

	t.Run("nil and empty values are unset", func(t *testing.T) {
		// Act
		nilList := GuardedSetting{Key: "run.env", Value: []string(nil)}.IsSet()
		emptyList := GuardedSetting{Key: "run.env", Value: []string{}}.IsSet()
		nilBool := GuardedSetting{Key: "run.dind.enabled", Value: (*bool)(nil)}.IsSet()
		emptyString := GuardedSetting{Key: "namespace", Value: ""}.IsSet()

		// Assert
		assert.False(t, nilList)
		assert.False(t, emptyList)
		assert.False(t, nilBool)
		assert.False(t, emptyString)
	})

	t.Run("explicit false is set", func(t *testing.T) {
		// Act
		set := GuardedSetting{Key: "run.proxy.enabled", Value: &disabled}.IsSet()

		// Assert
		assert.True(t, set)
	})
}

func Test_GuardedSetting_hash(t *testing.T) {
	t.Run("unset values hash the same", func(t *testing.T) {
		// Act
		empty := GuardedSetting{Key: "run.env", Value: []string{}}.hash()
		missing := GuardedSetting{}.hash()

		// Assert
		assert.Equal(t, missing, empty)
	})

	t.Run("a credential without tools and username hashes as before they existed", func(t *testing.T) {
		// Arrange
		creds := []Credential{{Preset: "github", Secret: "store:github"}}
		old := `[{"Preset":"github","Hosts":null,"Header":"","Host":"","Env":null,"Secret":"store:github"}]`
		sum := sha256.Sum256([]byte(old))

		// Act
		hash := GuardedSetting{Key: CredentialsSetting, Value: creds}.hash()

		// Assert
		assert.Equal(t, hex.EncodeToString(sum[:]), hash)
	})

	t.Run("a marketplace without plugins hashes as before plugins existed", func(t *testing.T) {
		// Arrange
		marketplaces := []Marketplace{{Name: "acme", URL: "https://example.test/acme.git"}}
		old := `[{"name":"acme","url":"https://example.test/acme.git"}]`
		sum := sha256.Sum256([]byte(old))

		// Act
		hash := GuardedSetting{Key: "marketplaces", Value: marketplaces}.hash()

		// Assert
		assert.Equal(t, hex.EncodeToString(sum[:]), hash)
	})

	t.Run("different values hash differently", func(t *testing.T) {
		// Act
		first := GuardedSetting{Key: "run.env", Value: []string{"A"}}.hash()
		second := GuardedSetting{Key: "run.env", Value: []string{"B"}}.hash()

		// Assert
		assert.NotEqual(t, first, second)
	})
}

func TestGuardedSetting_ReadBy(t *testing.T) {
	for _, tc := range []struct {
		name  string
		phase Phase
		build bool
		run   bool
		any   bool
	}{
		{name: "build setting is read by build only", phase: PhaseBuild, build: true},
		{name: "shared setting is read by every phase", phase: PhaseAny, build: true, run: true, any: true},
		{name: "run setting is read by run only", phase: PhaseRun, run: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			setting := GuardedSetting{Key: "example", Phase: tc.phase}

			// Act
			build := setting.ReadBy(PhaseBuild)
			run := setting.ReadBy(PhaseRun)
			anyPhase := setting.ReadBy(PhaseAny)

			// Assert
			assert.Equal(t, tc.build, build)
			assert.Equal(t, tc.run, run)
			assert.Equal(t, tc.any, anyPhase)
		})
	}
}

func TestLayer_RecordsAfterApproval(t *testing.T) {
	rc := &Config{Namespace: "work"}
	rc.Run.Env = []string{"A=1"}
	layer := Layer{Path: "/example.test/.agenticrc.toml", Config: rc}
	namespaceHash := GuardedSetting{Value: "work"}.hash()
	envHash := GuardedSetting{Value: rc.Run.Env}.hash()
	buildHash := GuardedSetting{Value: []string{"jq"}}.hash()
	namespace := ApprovalRecord{Hash: namespaceHash, Value: json.RawMessage(`"work"`)}
	env := ApprovalRecord{Hash: envHash, Value: json.RawMessage(`["A=1"]`)}
	build := ApprovalRecord{Hash: buildHash}

	for _, tc := range []struct {
		name  string
		phase Phase
		want  map[string]ApprovalRecord
	}{
		{
			name:  "records the phase's set settings with their value and keeps the others",
			phase: PhaseRun,
			want: map[string]ApprovalRecord{
				"namespace":          namespace,
				"run.env":            env,
				"build.apt_packages": build,
			},
		},
		{
			name:  "drops the phase's cleared settings",
			phase: PhaseBuild,
			want:  map[string]ApprovalRecord{"namespace": namespace},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			approved := map[string]ApprovalRecord{"build.apt_packages": build}

			// Act
			records := layer.RecordsAfterApproval(approved, tc.phase)

			// Assert
			assert.Equal(t, tc.want, records)
			assert.Equal(t, map[string]ApprovalRecord{"build.apt_packages": build}, approved, "approved is left as is")
		})
	}
}

func TestLayer_ChangedSettings(t *testing.T) {
	layerWith := func(build func(*Config)) Layer {
		rc := &Config{}
		build(rc)
		return Layer{Path: "/example.test/.agenticrc.toml", Config: rc}
	}
	noMounts := layerWith(func(*Config) {})
	mounts := layerWith(func(rc *Config) { rc.Run.Mounts = []string{"~/.example:/x:rw"} })
	aqua := layerWith(func(rc *Config) { rc.Build.AquaPackages = []string{"example/tool@v1.0.0"} })
	tenantCreds := func(host string) []Credential {
		return []Credential{{Preset: "github", Host: host, Secret: "/example.test/key"}}
	}
	otherTenant := layerWith(func(rc *Config) { rc.Run.Proxy.Credentials = tenantCreds("other.ghe.com") })
	acmeTenant := layerWith(func(rc *Config) { rc.Run.Proxy.Credentials = tenantCreds("acme.ghe.com") })
	approvedTenant := acmeTenant.RecordsAfterApproval(nil, PhaseRun)
	approvedMounts := mounts.RecordsAfterApproval(nil, PhaseRun)
	acmeWith := func(plugins ...string) []Marketplace {
		return []Marketplace{{Name: "acme", URL: "https://example.test/acme.git", Plugins: plugins}}
	}
	noPlugins := layerWith(func(rc *Config) { rc.Marketplaces = acmeWith() })
	withPlugin := layerWith(func(rc *Config) { rc.Marketplaces = acmeWith("dev") })
	approvedNoPlugins := noPlugins.RecordsAfterApproval(nil, PhaseRun)
	otherMount := map[string]ApprovalRecord{
		"run.mounts": {Hash: "example-hash", Value: json.RawMessage(`["~/.old:/x:ro"]`)},
	}
	notDecodable := map[string]ApprovalRecord{
		"run.mounts": {Hash: "example-hash", Value: json.RawMessage(`{}`)},
	}
	tools := layerWith(func(rc *Config) { rc.Tools = []Tool{{Name: "example"}} })
	olderToolFormat := map[string]ApprovalRecord{
		"tools": {Hash: "example-hash", Value: json.RawMessage(`[{"name":"example","install_url":"https://example.test"}]`)},
	}

	for _, tc := range []struct {
		name     string
		layer    Layer
		approved map[string]ApprovalRecord
		phase    Phase
		want     []GuardedSetting
	}{
		{
			name:  "unset setting never approved is unchanged",
			layer: noMounts,
			phase: PhaseRun,
		},
		{
			name:  "new setting is changed with a zero approved value",
			layer: mounts,
			phase: PhaseRun,
			want: []GuardedSetting{
				{
					Key:      "run.mounts",
					Value:    []string{"~/.example:/x:rw"},
					Phase:    PhaseRun,
					Approved: []string(nil),
				},
			},
		},
		{
			name:     "changed setting has its decoded approved value",
			layer:    mounts,
			approved: otherMount,
			phase:    PhaseRun,
			want: []GuardedSetting{
				{
					Key:      "run.mounts",
					Value:    []string{"~/.example:/x:rw"},
					Phase:    PhaseRun,
					Approved: []string{"~/.old:/x:ro"},
				},
			},
		},
		{
			name:     "approved value that does not decode is unknown",
			layer:    mounts,
			approved: notDecodable,
			phase:    PhaseRun,
			want: []GuardedSetting{
				{
					Key:   "run.mounts",
					Value: []string{"~/.example:/x:rw"},
					Phase: PhaseRun,
				},
			},
		},
		{
			name:     "approved value with fields no longer known is unknown",
			layer:    tools,
			approved: olderToolFormat,
			phase:    PhaseRun,
			want: []GuardedSetting{
				{
					Key:   "tools",
					Value: []Tool{{Name: "example"}},
					Phase: PhaseAny,
				},
			},
		},
		{
			name:     "approved setting is unchanged",
			layer:    mounts,
			approved: approvedMounts,
			phase:    PhaseRun,
		},
		{
			name:     "cleared approved setting is changed",
			layer:    noMounts,
			approved: approvedMounts,
			phase:    PhaseRun,
			want: []GuardedSetting{
				{
					Key:      "run.mounts",
					Value:    []string(nil),
					Phase:    PhaseRun,
					Approved: []string{"~/.example:/x:rw"},
				},
			},
		},
		{
			name:     "credential with a changed host is changed",
			layer:    otherTenant,
			approved: approvedTenant,
			phase:    PhaseRun,
			want: []GuardedSetting{
				{
					Key:      CredentialsSetting,
					Value:    tenantCreds("other.ghe.com"),
					Phase:    PhaseRun,
					Approved: tenantCreds("acme.ghe.com"),
				},
			},
		},
		{
			name:     "marketplace with an added plugin is changed",
			layer:    withPlugin,
			approved: approvedNoPlugins,
			phase:    PhaseRun,
			want: []GuardedSetting{
				{
					Key:      "marketplaces",
					Value:    acmeWith("dev"),
					Phase:    PhaseRun,
					Approved: acmeWith(),
				},
			},
		},
		{
			name:  "setting of another phase is unchanged",
			layer: aqua,
			phase: PhaseRun,
		},
		{
			name:  "setting of the phase is changed",
			layer: aqua,
			phase: PhaseBuild,
			want: []GuardedSetting{
				{
					Key:      "build.aqua_packages",
					Value:    []string{"example/tool@v1.0.0"},
					Phase:    PhaseBuild,
					Approved: []string(nil),
				},
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			changed := tc.layer.ChangedSettings(tc.approved, tc.phase)

			// Assert
			compared := withoutEffects(changed)
			assert.Equal(t, tc.want, compared)
		})
	}
}

// withoutEffects clears each setting's Effect.
func withoutEffects(settings []GuardedSetting) []GuardedSetting {
	var cleared []GuardedSetting
	for _, setting := range settings {
		setting.Effect = ""
		cleared = append(cleared, setting)
	}
	return cleared
}
