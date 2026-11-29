package agenticrc

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"reflect"
	"slices"
	"strings"
)

// CredentialsSetting is the guarded key of the proxy credentials, which read host secrets and send them out.
const CredentialsSetting = "run.proxy.credentials"

// Phase is the commands that read, and so approve, a guarded setting.
type Phase int

const (
	// PhaseRun is `agentic run`: all but build settings.
	PhaseRun Phase = iota + 1
	// PhaseBuild is build, update and a run's update offer: build and shared settings.
	PhaseBuild
	// PhaseAny is any command: shared settings only.
	PhaseAny
)

// sharedSettings are read by both run and build.
var sharedSettings = []string{
	"root",
	"namespace",
	"docker_context",
}

// GuardedSetting is a key of a config file that reaches past the container, so changing it needs the user's approval.
type GuardedSetting struct {
	Key   string
	Value any
}

// IsSet reports whether the setting has a value; an empty list counts as unset.
func (s GuardedSetting) IsSet() bool {
	v := reflect.ValueOf(s.Value)
	if !v.IsValid() {
		return false
	}
	if v.Kind() == reflect.Slice || v.Kind() == reflect.Map {
		return v.Len() > 0
	}
	return !v.IsZero()
}

// ReadBy reports whether phase p reads the setting.
func (s GuardedSetting) ReadBy(p Phase) bool {
	shared := slices.Contains(sharedSettings, s.Key)
	build := strings.HasPrefix(s.Key, "build.")
	switch p {
	case PhaseRun:
		return !build
	case PhaseBuild:
		return build || shared
	default:
		return shared
	}
}

// hash returns the hex SHA-256 of the setting's value, the same for every unset one.
func (s GuardedSetting) hash() string {
	var data []byte
	if s.IsSet() {
		// Config values are plain data and always marshal
		data, _ = json.Marshal(s.Value)
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// GuardedSettings returns c's keys that can reach the host, the network or other projects, in config file order.
func (c *Config) GuardedSettings() []GuardedSetting {
	return []GuardedSetting{
		{"root", c.Root},
		{"namespace", c.Namespace},
		{"docker_context", c.DockerContext},
		{"marketplaces", c.Marketplaces},
		{"build.bases", c.Build.Bases},
		{"build.apt_packages", c.Build.AptPackages},
		{"build.aqua_packages", c.Build.AquaPackages},
		{"build.versions", c.Build.Versions},
		{"build.custom_installs", c.Build.CustomInstalls},
		{"run.mounts", c.Run.Mounts},
		{"run.env", c.Run.Env},
		{"run.ports", c.Run.Ports},
		{"run.args", c.Run.Args},
		{"run.runtime", c.Run.Runtime},
		{"run.proxy.enabled", c.Run.Proxy.Enabled},
		{"run.proxy.mode", c.Run.Proxy.Mode},
		{"run.proxy.backend", c.Run.Proxy.Backend},
		{"run.proxy.allowed_hosts", c.Run.Proxy.AllowedHosts},
		{"run.proxy.allowed_paths", c.Run.Proxy.AllowedPaths},
		{CredentialsSetting, c.Run.Proxy.Credentials},
		{"run.dind.enabled", c.Run.Dind.Enabled},
	}
}

// Approve returns approved with l's phase settings recorded; others keep their record.
func (l Layer) Approve(approved map[string]string, phase Phase) map[string]string {
	hashes := maps.Clone(approved)
	if hashes == nil {
		hashes = make(map[string]string)
	}
	for _, setting := range l.Config.GuardedSettings() {
		if !setting.ReadBy(phase) {
			continue
		}
		if setting.IsSet() {
			hashes[setting.Key] = setting.hash()
		} else {
			delete(hashes, setting.Key)
		}
	}
	return hashes
}

// ChangedSettings returns l's phase settings that differ from approved; a missing key counts as approved unset.
func (l Layer) ChangedSettings(approved map[string]string, phase Phase) []GuardedSetting {
	var changed []GuardedSetting
	for _, setting := range l.Config.GuardedSettings() {
		if !setting.ReadBy(phase) {
			continue
		}
		want, ok := approved[setting.Key]
		if !ok {
			want = GuardedSetting{}.hash()
		}
		if setting.hash() != want {
			changed = append(changed, setting)
		}
	}
	return changed
}
