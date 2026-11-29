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

// lineKind is how the prompt shows a value line.
type lineKind int

const (
	lineValue lineKind = iota
	lineAdded
	lineRemoved
	lineUnchanged
)

// valueLine is one line of a setting's value in the prompt.
type valueLine struct {
	kind lineKind
	text string
}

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

// describeSetting returns setting's key, effect and value lines, as a diff when its approved value is known.
func describeSetting(setting agenticrc.GuardedSetting) (string, string, []valueLine) {
	key := setting.Key
	if !setting.IsSet() {
		key += " (removed)"
	}
	effect := settingEffects[setting.Key]

	if setting.Approved != nil {
		return key, effect, diffValue(setting.Approved, setting.Value)
	}
	return key, effect, fullValue(setting)
}

// fullValue returns setting's value lines, none when unset.
func fullValue(setting agenticrc.GuardedSetting) []valueLine {
	if !setting.IsSet() {
		return nil
	}

	var lines []valueLine
	for _, text := range describeValue(setting.Value) {
		lines = append(lines, valueLine{lineValue, text})
	}
	return lines
}

// diffValue returns the items added and removed from oldValue to newValue, and a count of the rest.
func diffValue(oldValue, newValue any) []valueLine {
	oldItems := valueItems(oldValue)
	newItems := valueItems(newValue)
	added, unchanged := subtractItems(newItems, oldItems)
	removed, _ := subtractItems(oldItems, newItems)

	lines := markItems(lineAdded, "+ ", added)
	lines = append(lines, markItems(lineRemoved, "- ", removed)...)
	if unchanged > 0 {
		count := "(" + strconv.Itoa(unchanged) + " unchanged)"
		lines = append(lines, valueLine{lineUnchanged, count})
	}
	return lines
}

// valueItems splits value into its lines per list element or map entry, or one item for a scalar; none when unset.
func valueItems(value any) [][]string {
	setting := agenticrc.GuardedSetting{Value: value}
	if !setting.IsSet() {
		return nil
	}

	v := reflect.ValueOf(value)
	var items [][]string
	switch v.Kind() {
	case reflect.Slice:
		for i := range v.Len() {
			elem := v.Index(i).Interface()
			items = append(items, describeValue(elem))
		}
	case reflect.Map:
		for _, line := range describeValue(value) {
			items = append(items, []string{line})
		}
	default:
		items = append(items, describeValue(value))
	}
	return items
}

// subtractItems returns the items not in other, each copy matched once, and how many were.
func subtractItems(items, other [][]string) ([][]string, int) {
	inOther := make(map[string]int, len(other))
	for _, item := range other {
		inOther[itemKey(item)]++
	}

	var rest [][]string
	matched := 0
	for _, item := range items {
		key := itemKey(item)
		if inOther[key] > 0 {
			inOther[key]--
			matched++
			continue
		}
		rest = append(rest, item)
	}
	return rest, matched
}

// itemKey joins item's lines, so equal items compare equal.
func itemKey(item []string) string {
	return strings.Join(item, "\n")
}

// markItems returns items' lines as kind, each item's first line marked and the rest indented under it.
func markItems(kind lineKind, mark string, items [][]string) []valueLine {
	var lines []valueLine
	for _, item := range items {
		for i, text := range item {
			prefix := nested
			if i == 0 {
				prefix = mark
			}
			lines = append(lines, valueLine{kind, prefix + text})
		}
	}
	return lines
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
