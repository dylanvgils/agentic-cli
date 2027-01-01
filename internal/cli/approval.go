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

// describeSetting returns setting's key, effect and value lines, as a diff when its approved value is known.
func describeSetting(setting agenticrc.GuardedSetting) (string, string, []valueLine) {
	key := setting.Key
	if !setting.IsSet() {
		key += " (removed)"
	}
	effect := setting.Effect

	approvedTools, isTools := setting.Approved.([]agenticrc.Tool)
	if isTools {
		tools, _ := setting.Value.([]agenticrc.Tool)
		return key, effect, diffTools(approvedTools, tools)
	}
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

// diffValue returns the items added, removed and reordered, and a count of the unchanged.
func diffValue(oldValue, newValue any) []valueLine {
	oldItems := valueItems(oldValue)
	newItems := valueItems(newValue)
	lines, unchanged := diffItems(oldItems, newItems)
	if unchanged > 0 {
		lines = append(lines, valueLine{lineUnchanged, unchangedCount(unchanged)})
	}
	return lines
}

// diffItems returns lines for items added, removed and reordered, and how many stayed.
func diffItems(oldItems, newItems [][]string) ([]valueLine, int) {
	added, unchanged := subtractItems(newItems, oldItems)
	removed, _ := subtractItems(oldItems, newItems)

	lines := markItems(lineAdded, "+ ", added)
	lines = append(lines, markItems(lineRemoved, "- ", removed)...)

	oldKept, _ := subtractItems(oldItems, removed)
	newKept, _ := subtractItems(newItems, added)
	if !reflect.DeepEqual(oldKept, newKept) {
		lines = append(lines, valueLine{lineValue, "order changed"})
	}
	return lines, unchanged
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
		return describeStringMap(value)
	case map[string][]string:
		return describeArgs(value)
	case agenticrc.CustomInstall:
		return describeInstall(value)
	case agenticrc.Credential:
		return describeCredential(value)
	case agenticrc.Tool:
		return describeTool(value)
	case agenticrc.Marketplace:
		return []string{describeMarketplace(value)}
	case agenticrc.AllowedPath:
		return []string{showText(value.Host) + ": " + showAll(value.Paths)}
	}

	if v := reflect.ValueOf(value); v.Kind() == reflect.Slice {
		var lines []string
		for i := range v.Len() {
			item := v.Index(i).Interface()
			lines = append(lines, describeValue(item)...)
		}
		return lines
	}

	// Config values are plain data and always marshal
	data, _ := json.Marshal(value)
	return []string{string(data)}
}

// describeStringMap renders one sorted `key = value` line per entry.
func describeStringMap(values map[string]string) []string {
	var lines []string
	for _, key := range slices.Sorted(maps.Keys(values)) {
		lines = append(lines, showText(key)+" = "+showText(values[key]))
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

	lines := []string{target}
	if cred.Host != "" {
		lines = append(lines, nested+"host "+showText(cred.Host))
	}
	if cred.Username != "" {
		lines = append(lines, nested+"username "+showText(cred.Username))
	}
	if cred.Push {
		lines = append(lines, nested+"push allowed")
	}
	lines = append(lines, nested+"secret "+showText(cred.Secret))
	if len(cred.Env) > 0 {
		lines = append(lines, nested+"env "+showAll(cred.Env))
	}
	if len(cred.Tools) > 0 {
		lines = append(lines, nested+"tools "+showAll(cred.Tools))
	}
	return lines
}

// describeMarketplace renders a marketplace's name, url, tools and plugins.
func describeMarketplace(marketplace agenticrc.Marketplace) string {
	line := showText(marketplace.Name) + " " + showText(marketplace.URL)
	if len(marketplace.Tools) > 0 {
		line += " (tools " + showAll(marketplace.Tools) + ")"
	}
	if len(marketplace.Plugins) > 0 {
		line += " (plugins " + showAll(marketplace.Plugins) + ")"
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
	shown := showEach(values)
	return strings.Join(shown, ", ")
}

// showEach renders each value with showText.
func showEach(values []string) []string {
	lines := make([]string, 0, len(values))
	for _, value := range values {
		lines = append(lines, showText(value))
	}
	return lines
}

// showText quotes s only when needed, so escape sequences print as text.
func showText(s string) string {
	notPrint := func(r rune) bool { return !strconv.IsPrint(r) }
	if s == "" || strings.TrimSpace(s) != s || !utf8.ValidString(s) || strings.ContainsFunc(s, notPrint) {
		return strconv.Quote(s)
	}
	return s
}

// unchangedCount renders a count of unchanged items.
func unchangedCount(n int) string {
	return "(" + strconv.Itoa(n) + " unchanged)"
}
