package cli

import (
	"encoding/json"
	"strconv"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
)

// toolGroup is one effect of a custom tool, with a line per thing it allows.
type toolGroup struct {
	heading string
	lines   []string
}

// describeTool renders a tool's name with its approval-relevant fields grouped by effect below.
func describeTool(tool agenticrc.Tool) []string {
	lines := []string{showText(tool.Name)}
	for _, group := range toolGroups(tool) {
		lines = append(lines, nested+group.heading)
		for _, line := range group.lines {
			lines = append(lines, nested+nested+line)
		}
	}
	return lines
}

// diffTools returns the tools added and removed from oldTools to newTools, and the changed lines of the rest.
func diffTools(oldTools, newTools []agenticrc.Tool) []valueLine {
	oldByName := make(map[string]agenticrc.Tool, len(oldTools))
	for _, tool := range oldTools {
		oldByName[tool.Name] = tool
	}
	newNames := make(map[string]bool, len(newTools))

	var lines []valueLine
	unchanged := 0
	for _, tool := range newTools {
		newNames[tool.Name] = true
		oldTool, found := oldByName[tool.Name]
		switch {
		case !found:
			added := [][]string{describeTool(tool)}
			lines = append(lines, markItems(lineAdded, "+ ", added)...)
		case toolKey(oldTool) == toolKey(tool):
			unchanged++
		default:
			lines = append(lines, diffTool(oldTool, tool)...)
		}
	}

	for _, tool := range oldTools {
		if !newNames[tool.Name] {
			lines = append(lines, valueLine{lineRemoved, "- " + showText(tool.Name)})
		}
	}
	if unchanged > 0 {
		lines = append(lines, valueLine{lineUnchanged, unchangedCount(unchanged)})
	}
	return lines
}

// diffTool returns a changed tool's name with the lines added and removed per group, and a count of the rest.
func diffTool(oldTool, newTool agenticrc.Tool) []valueLine {
	lines := []valueLine{{lineValue, nested + showText(newTool.Name)}}
	oldGroups := groupLines(oldTool)
	unchanged := 0
	for _, group := range toolGroupsOf(oldTool, newTool) {
		newItems := lineItems(group.lines)
		oldItems := lineItems(oldGroups[group.heading])
		added, matched := subtractItems(newItems, oldItems)
		removed, _ := subtractItems(oldItems, newItems)
		unchanged += matched
		if len(added) == 0 && len(removed) == 0 {
			continue
		}

		lines = append(lines, valueLine{lineValue, nested + nested + group.heading})
		indent := nested + nested + nested
		lines = append(lines, markItems(lineAdded, indent+"+ ", added)...)
		lines = append(lines, markItems(lineRemoved, indent+"- ", removed)...)
	}

	if len(lines) == 1 {
		lines = append(lines, valueLine{lineValue, nested + nested + "other fields changed"})
	}
	if unchanged > 0 {
		lines = append(lines, valueLine{lineUnchanged, nested + nested + unchangedCount(unchanged)})
	}
	return lines
}

// toolGroups returns tool's fields that need approval, by effect; empty groups are left out.
func toolGroups(tool agenticrc.Tool) []toolGroup {
	all := []toolGroup{
		{"build time:", buildTimeLines(tool)},
		{"network:", showEach(tool.Run.AllowedHosts)},
		{"credentials:", showEach(tool.Run.CredentialPresets)},
		{"host files:", stateLines(tool.Run.State)},
	}

	var groups []toolGroup
	for _, group := range all {
		if len(group.lines) > 0 {
			groups = append(groups, group)
		}
	}
	return groups
}

// toolGroupsOf returns newTool's groups plus empty ones for groups only oldTool has, so their lines show as removed.
func toolGroupsOf(oldTool, newTool agenticrc.Tool) []toolGroup {
	groups := toolGroups(newTool)
	present := make(map[string]bool, len(groups))
	for _, group := range groups {
		present[group.heading] = true
	}
	for _, group := range toolGroups(oldTool) {
		if !present[group.heading] {
			groups = append(groups, toolGroup{heading: group.heading})
		}
	}
	return groups
}

// groupLines returns tool's group lines by heading.
func groupLines(tool agenticrc.Tool) map[string][]string {
	groups := toolGroups(tool)
	byHeading := make(map[string][]string, len(groups))
	for _, group := range groups {
		byHeading[group.heading] = group.lines
	}
	return byHeading
}

// buildTimeLines renders what a tool runs and installs at build time.
func buildTimeLines(tool agenticrc.Tool) []string {
	install := tool.Install
	user := "as root"
	if install.AsUser {
		user = "as user"
	}

	lines := []string{
		"script " + showText(install.URL) + " (" + user + ")",
		"sha256 " + showText(install.Checksum),
	}
	lines = append(lines, prefixEach("arg ", install.Args)...)
	lines = append(lines, prefixEach("after ", install.After)...)
	lines = append(lines, "version "+showText(install.VersionCommand))
	lines = append(lines, prefixEach("base ", tool.Build.Bases)...)
	lines = append(lines, prefixEach("apt ", tool.Build.AptPackages)...)
	return lines
}

// stateLines renders each state dir as `name -> container path`.
func stateLines(states []agenticrc.ToolState) []string {
	lines := make([]string, 0, len(states))
	for _, state := range states {
		lines = append(lines, showText(state.Name)+" -> "+showText(state.Path))
	}
	return lines
}

// prefixEach renders each value with showText after prefix.
func prefixEach(prefix string, values []string) []string {
	lines := make([]string, 0, len(values))
	for _, value := range values {
		lines = append(lines, prefix+showText(value))
	}
	return lines
}

// showEach renders each value with showText.
func showEach(values []string) []string {
	return prefixEach("", values)
}

// lineItems makes each line its own diff item.
func lineItems(lines []string) [][]string {
	items := make([][]string, 0, len(lines))
	for _, line := range lines {
		items = append(items, []string{line})
	}
	return items
}

// toolKey returns tool as JSON, equal for tools the approval hash treats as equal.
func toolKey(tool agenticrc.Tool) string {
	// Config values are plain data and always marshal
	data, _ := json.Marshal(tool)
	return string(data)
}

// unchangedCount renders a count of unchanged items.
func unchangedCount(n int) string {
	return "(" + strconv.Itoa(n) + " unchanged)"
}
