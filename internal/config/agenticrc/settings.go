package agenticrc

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"reflect"
)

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

// ApprovalRecord is an approved guarded setting; the hash decides, the value is for the diff.
type ApprovalRecord struct {
	Hash  string          `json:"hash"`
	Value json.RawMessage `json:"value"`
}

// GuardedSetting is a key of a config file that reaches past the container, so changing it needs the user's approval.
type GuardedSetting struct {
	Key   string
	Value any
	// Phase is the commands that read it
	Phase Phase
	// Effect is what approving it allows
	Effect string
	// Approved is a changed setting's approved value, nil when unknown
	Approved any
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
func (c *Config) GuardedSettings() []GuardedSetting { //nolint:funlen // one flat entry per setting
	return []GuardedSetting{
		{
			Key:    RootSetting,
			Value:  c.Root,
			Phase:  PhaseAny,
			Effect: "stops loading .agenticrc.toml files above this one",
		},
		{
			Key:    "namespace",
			Value:  c.Namespace,
			Phase:  PhaseAny,
			Effect: "which image set runs are started from",
		},
		{
			Key:    DockerContextSetting,
			Value:  c.DockerContext,
			Phase:  PhaseAny,
			Effect: "which Docker daemon runs the container",
		},
		{
			Key:    "marketplaces",
			Value:  c.Marketplaces,
			Phase:  PhaseRun,
			Effect: "plugin repos cloned and mounted into the container, with the listed plugins installed",
		},
		{
			Key:    ToolsSetting,
			Value:  c.Tools,
			Phase:  PhaseAny,
			Effect: "coding tools this project defines in .agentic/tools: install scripts run at build time, with their mounts, hosts and credentials",
		},
		{
			Key:    "build.bases",
			Value:  c.Build.Bases,
			Phase:  PhaseBuild,
			Effect: "extra toolchain layers built into the image",
		},
		{
			Key:    "build.apt_packages",
			Value:  c.Build.AptPackages,
			Phase:  PhaseBuild,
			Effect: "Debian packages installed into the image",
		},
		{
			Key:    "build.aqua_packages",
			Value:  c.Build.AquaPackages,
			Phase:  PhaseBuild,
			Effect: "GitHub-released binaries installed into the image",
		},
		{
			Key:    "build.versions",
			Value:  c.Build.Versions,
			Phase:  PhaseBuild,
			Effect: "toolchain versions installed into the image",
		},
		{
			Key:    "build.custom_installs",
			Value:  c.Build.CustomInstalls,
			Phase:  PhaseBuild,
			Effect: "shell commands run at build time, unsandboxed",
		},
		{
			Key:    "run.mounts",
			Value:  c.Run.Mounts,
			Phase:  PhaseRun,
			Effect: "host paths mounted into the container",
		},
		{
			Key:    "run.env",
			Value:  c.Run.Env,
			Phase:  PhaseRun,
			Effect: "host environment passed into the container",
		},
		{
			Key:    "run.ports",
			Value:  c.Run.Ports,
			Phase:  PhaseRun,
			Effect: "host ports that connect to the container",
		},
		{
			Key:    "run.args",
			Value:  c.Run.Args,
			Phase:  PhaseRun,
			Effect: "extra args passed to the tool",
		},
		{
			Key:    "run.allowed_tools",
			Value:  c.Run.AllowedTools,
			Phase:  PhaseAny,
			Effect: "which tools may be built and run in this directory tree",
		},
		{
			Key:    "run.runtime",
			Value:  c.Run.Runtime,
			Phase:  PhaseRun,
			Effect: "whether the tool runs in a Docker container or a microsandbox VM",
		},
		{
			Key:    "run.proxy.enabled",
			Value:  c.Run.Proxy.Enabled,
			Phase:  PhaseRun,
			Effect: "whether egress is limited to the allowlist proxy; false opens the network",
		},
		{
			Key:    "run.proxy.mode",
			Value:  c.Run.Proxy.Mode,
			Phase:  PhaseRun,
			Effect: "whether hosts off the allowlist are blocked or only logged",
		},
		{
			Key:    "run.proxy.backend",
			Value:  c.Run.Proxy.Backend,
			Phase:  PhaseRun,
			Effect: "whether microsandbox enforces the allowlist with its own rules or agentic-proxy",
		},
		{
			Key:    "run.proxy.allowed_hosts",
			Value:  c.Run.Proxy.AllowedHosts,
			Phase:  PhaseRun,
			Effect: "hosts the container may reach",
		},
		{
			Key:    "run.proxy.allowed_paths",
			Value:  c.Run.Proxy.AllowedPaths,
			Phase:  PhaseRun,
			Effect: "paths the container may reach on hosts the proxy decrypts",
		},
		{
			Key:    CredentialsSetting,
			Value:  c.Run.Proxy.Credentials,
			Phase:  PhaseRun,
			Effect: "host secrets the proxy reads and sends to these hosts",
		},
		{
			Key:    "run.dind.enabled",
			Value:  c.Run.Dind.Enabled,
			Phase:  PhaseRun,
			Effect: "whether the container gets its own Docker daemon",
		},
	}
}

// RecordsAfterApproval returns a copy of approved, updated with l's phase settings.
func (l Layer) RecordsAfterApproval(approved map[string]ApprovalRecord, phase Phase) map[string]ApprovalRecord {
	records := maps.Clone(approved)
	if records == nil {
		records = make(map[string]ApprovalRecord)
	}

	for _, setting := range l.Config.GuardedSettings() {
		if !setting.ReadBy(phase) {
			continue
		}
		if setting.IsSet() {
			// Config values are plain data and always marshal
			value, _ := json.Marshal(setting.Value)
			records[setting.Key] = ApprovalRecord{Hash: setting.hash(), Value: value}
		} else {
			delete(records, setting.Key)
		}
	}

	return records
}

// ChangedSettings returns l's phase settings that differ from approved; a missing key counts as approved unset.
func (l Layer) ChangedSettings(approved map[string]ApprovalRecord, phase Phase) []GuardedSetting {
	var changed []GuardedSetting
	for _, setting := range l.Config.GuardedSettings() {
		if !setting.ReadBy(phase) {
			continue
		}
		record, ok := approved[setting.Key]
		if !ok {
			record.Hash = GuardedSetting{}.hash()
		}
		if setting.hash() != record.Hash {
			setting.Approved = approvedValue(setting, record, ok)
			changed = append(changed, setting)
		}
	}
	return changed
}

// approvedValue decodes record as setting's type: the zero value when not recorded, nil when it doesn't decode.
// Unknown fields fail it, so an older format shows in full, not as a diff.
func approvedValue(setting GuardedSetting, record ApprovalRecord, recorded bool) any {
	valueType := reflect.TypeOf(setting.Value)
	if !recorded {
		return reflect.Zero(valueType).Interface()
	}

	value := reflect.New(valueType)
	reader := bytes.NewReader(record.Value)
	decoder := json.NewDecoder(reader)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(value.Interface()); err != nil {
		return nil
	}
	return value.Elem().Interface()
}
