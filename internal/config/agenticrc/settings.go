package agenticrc

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"reflect"
)

// CredentialsSetting is the guarded key of the proxy credentials, which read host secrets and send them out.
const CredentialsSetting = "run.proxy.credentials"

// Phase is a set of commands that read, and so approve, a guarded setting.
type Phase int

const (
	// PhaseBuild is build, update and a run's update offer.
	PhaseBuild Phase = 1 << iota
	// PhaseRun is `agentic run`.
	PhaseRun
	// PhaseAny is every command, for settings both build and run read.
	PhaseAny = PhaseBuild | PhaseRun
)

// GuardedSetting is a key of a config file that reaches past the container, so changing it needs the user's approval.
type GuardedSetting struct {
	Key   string
	Value any
	// Phase is the commands that read it
	Phase Phase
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

// ReadBy reports whether every command in p reads the setting.
func (s GuardedSetting) ReadBy(p Phase) bool {
	return s.Phase&p == p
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
		{"root", c.Root, PhaseAny},
		{"namespace", c.Namespace, PhaseAny},
		{"docker_context", c.DockerContext, PhaseAny},
		{"marketplaces", c.Marketplaces, PhaseRun},
		{"build.bases", c.Build.Bases, PhaseBuild},
		{"build.apt_packages", c.Build.AptPackages, PhaseBuild},
		{"build.aqua_packages", c.Build.AquaPackages, PhaseBuild},
		{"build.versions", c.Build.Versions, PhaseBuild},
		{"build.custom_installs", c.Build.CustomInstalls, PhaseBuild},
		{"run.mounts", c.Run.Mounts, PhaseRun},
		{"run.env", c.Run.Env, PhaseRun},
		{"run.ports", c.Run.Ports, PhaseRun},
		{"run.args", c.Run.Args, PhaseRun},
		{"run.runtime", c.Run.Runtime, PhaseRun},
		{"run.proxy.enabled", c.Run.Proxy.Enabled, PhaseRun},
		{"run.proxy.mode", c.Run.Proxy.Mode, PhaseRun},
		{"run.proxy.backend", c.Run.Proxy.Backend, PhaseRun},
		{"run.proxy.allowed_hosts", c.Run.Proxy.AllowedHosts, PhaseRun},
		{"run.proxy.allowed_paths", c.Run.Proxy.AllowedPaths, PhaseRun},
		{CredentialsSetting, c.Run.Proxy.Credentials, PhaseRun},
		{"run.dind.enabled", c.Run.Dind.Enabled, PhaseRun},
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
