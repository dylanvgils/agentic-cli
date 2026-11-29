package cli

import (
	"encoding/json"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
)

// nested indents a value's sub-lines under it.
const nested = "  "

// settingEffects says in a few words what each guarded setting controls, so the prompt shows what approving it allows.
var settingEffects = map[string]string{
	"root":                       "stops loading .agenticrc.toml files above this one",
	"namespace":                  "which image set runs are started from",
	"docker_context":             "which Docker daemon runs the container",
	"marketplaces":               "plugin repos cloned and mounted into the container",
	"build.bases":                "extra toolchain layers built into the image",
	"build.apt_packages":         "Debian packages installed into the image",
	"build.aqua_packages":        "GitHub-released binaries installed into the image",
	"build.versions":             "toolchain versions installed into the image",
	"build.custom_installs":      "shell commands run at build time, unsandboxed",
	"run.mounts":                 "host paths mounted into the container",
	"run.env":                    "host environment passed into the container",
	"run.ports":                  "host ports that connect to the container",
	"run.args":                   "extra args passed to the tool",
	"run.runtime":                "whether the tool runs in a Docker container or a microsandbox VM",
	"run.proxy.enabled":          "whether egress is limited to the allowlist proxy",
	"run.proxy.mode":             "whether hosts off the allowlist are blocked or only logged",
	"run.proxy.backend":          "whether microsandbox enforces the allowlist with its own rules or agentic-proxy",
	"run.proxy.allowed_hosts":    "hosts the container may reach",
	"run.proxy.allowed_paths":    "paths the container may reach on hosts the proxy decrypts",
	agenticrc.CredentialsSetting: "host secrets the proxy reads and sends to these hosts",
	"run.dind.enabled":           "whether the container gets its own Docker daemon",
}

// describeSetting returns setting's key, effect and value lines.
func describeSetting(setting agenticrc.GuardedSetting) (string, string, []string) {
	effect := settingEffects[setting.Key]
	if !setting.IsSet() {
		return setting.Key + " (removed)", effect, nil
	}
	return setting.Key, effect, describeValue(setting.Value)
}

// describeValue renders value as plain lines, sub-lines indented.
func describeValue(value any) []string {
	switch value := value.(type) {
	case string:
		return []string{showText(value)}
	case *bool:
		return []string{strconv.FormatBool(*value)}
	case map[string]string:
		return describeVersions(value)
	case map[string][]string:
		return describeArgs(value)
	case agenticrc.CustomInstall:
		return describeInstall(value)
	case agenticrc.Credential:
		return describeCredential(value)
	case agenticrc.Marketplace:
		return []string{describeMarketplace(value)}
	case agenticrc.AllowedPath:
		return []string{showText(value.Host) + ": " + showAll(value.Paths)}
	}

	if v := reflect.ValueOf(value); v.Kind() == reflect.Slice {
		var lines []string
		for i := range v.Len() {
			lines = append(lines, describeValue(v.Index(i).Interface())...)
		}
		return lines
	}

	// Config values are plain data and always marshal
	data, _ := json.Marshal(value)
	return []string{string(data)}
}

// describeVersions renders one sorted `tool = version` line per entry.
func describeVersions(versions map[string]string) []string {
	var lines []string
	for _, tool := range slices.Sorted(maps.Keys(versions)) {
		lines = append(lines, showText(tool)+" = "+showText(versions[tool]))
	}
	return lines
}

// describeArgs renders one sorted `tool: args` line per entry.
func describeArgs(args map[string][]string) []string {
	var lines []string
	for _, tool := range slices.Sorted(maps.Keys(args)) {
		shown := make([]string, len(args[tool]))
		for i, arg := range args[tool] {
			shown[i] = showText(arg)
		}
		lines = append(lines, showText(tool)+": "+strings.Join(shown, " "))
	}
	return lines
}

// describeInstall renders an install's name with its commands below.
func describeInstall(install agenticrc.CustomInstall) []string {
	lines := []string{showText(install.Name) + ":"}
	for _, command := range install.Run {
		lines = append(lines, nested+showText(command))
	}
	return lines
}

// describeCredential renders where a secret is sent, with its source and env vars below.
func describeCredential(cred agenticrc.Credential) []string {
	target := "preset " + showText(cred.Preset)
	if cred.Preset == "" {
		target = "header " + showText(cred.Header) + " on " + showAll(cred.Hosts)
	}

	lines := []string{target, nested + "secret " + showText(cred.Secret)}
	if len(cred.Env) > 0 {
		lines = append(lines, nested+"env "+showAll(cred.Env))
	}
	return lines
}

// describeMarketplace renders a marketplace's name, url and tools.
func describeMarketplace(marketplace agenticrc.Marketplace) string {
	line := showText(marketplace.Name) + " " + showText(marketplace.URL)
	if len(marketplace.Tools) > 0 {
		line += " (tools " + showAll(marketplace.Tools) + ")"
	}
	return line
}

// settingKeys returns the keys of settings, comma-separated.
func settingKeys(settings []agenticrc.GuardedSetting) string {
	keys := make([]string, 0, len(settings))
	for _, setting := range settings {
		keys = append(keys, setting.Key)
	}
	return strings.Join(keys, ", ")
}

// showAll joins values shown with showText.
func showAll(values []string) string {
	shown := make([]string, len(values))
	for i, value := range values {
		shown[i] = showText(value)
	}
	return strings.Join(shown, ", ")
}

// showText quotes s only when needed, so escape sequences print as text.
func showText(s string) string {
	notPrint := func(r rune) bool { return !strconv.IsPrint(r) }
	if s == "" || strings.TrimSpace(s) != s || !utf8.ValidString(s) || strings.ContainsFunc(s, notPrint) {
		return strconv.Quote(s)
	}
	return s
}
