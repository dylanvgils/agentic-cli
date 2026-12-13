package cli

import (
	"encoding/json"
	"strconv"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
)

// Effect headings a tool's fields are grouped under.
const (
	buildTimeGroup   = "build time:"
	networkGroup     = "network:"
	credentialsGroup = "credentials:"
	hostFilesGroup   = "host files:"
)

// toolSection is the lines of one key of a custom tool, under the effect it has; scalars share an unlabeled one.
type toolSection struct {
	group string
	label string
	lines []string
}

// key identifies the section across tool versions.
func (s toolSection) key() string {
	return s.group + "\x00" + s.label
}

// toolPrinter writes a tool's sections, each group and label heading once.
type toolPrinter struct {
	indent    string
	lines     []valueLine
	lastGroup string
}

// heading writes section's group line unless the previous section did, and its label line.
func (p *toolPrinter) heading(section toolSection) {
	if section.group != p.lastGroup {
		p.lines = append(p.lines, valueLine{lineValue, p.indent + nested + section.group})
		p.lastGroup = section.group
	}
	if section.label != "" {
		p.lines = append(p.lines, valueLine{lineValue, p.indent + nested + nested + section.label})
	}
}

// itemIndent returns the indent of section's lines.
func (p *toolPrinter) itemIndent(section toolSection) string {
	indent := p.indent + nested + nested
	if section.label != "" {
		indent += nested
	}
	return indent
}

// describeTool renders a tool's name with its approval-relevant keys grouped by effect below.
func describeTool(tool agenticrc.Tool) []string {
	printer := &toolPrinter{}
	for _, section := range toolSections(tool) {
		printer.heading(section)
		indent := printer.itemIndent(section)
		for _, line := range section.lines {
			printer.lines = append(printer.lines, valueLine{lineValue, indent + line})
		}
	}

	lines := []string{showText(tool.Name)}
	for _, line := range printer.lines {
		lines = append(lines, line.text)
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

// diffTool returns a changed tool's name with the lines added and removed per key, and a count of the rest.
func diffTool(oldTool, newTool agenticrc.Tool) []valueLine {
	printer := &toolPrinter{indent: nested}
	oldLines := sectionLines(oldTool)
	unchanged := 0
	for _, section := range sectionsOf(oldTool, newTool) {
		newItems := lineItems(section.lines)
		oldItems := lineItems(oldLines[section.key()])
		added, matched := subtractItems(newItems, oldItems)
		removed, _ := subtractItems(oldItems, newItems)
		unchanged += matched
		if len(added) == 0 && len(removed) == 0 {
			continue
		}

		printer.heading(section)
		indent := printer.itemIndent(section)
		printer.lines = append(printer.lines, markItems(lineAdded, indent+"+ ", added)...)
		printer.lines = append(printer.lines, markItems(lineRemoved, indent+"- ", removed)...)
	}

	lines := []valueLine{{lineValue, nested + showText(newTool.Name)}}
	lines = append(lines, printer.lines...)
	if len(printer.lines) == 0 {
		lines = append(lines, valueLine{lineValue, nested + nested + "other fields changed"})
	}
	if unchanged > 0 {
		lines = append(lines, valueLine{lineUnchanged, nested + nested + unchangedCount(unchanged)})
	}
	return lines
}

// toolSections returns tool's keys that need approval, grouped by effect; empty ones are left out.
func toolSections(tool agenticrc.Tool) []toolSection {
	install := tool.Install
	build := tool.Build
	run := tool.Run
	user := "as root"
	if install.AsUser {
		user = "as user"
	}
	scalars := []string{
		"script " + showText(install.URL) + " (" + user + ")",
		"sha256 " + showText(install.Checksum),
		"version " + showText(install.VersionCommand),
	}

	all := []toolSection{
		{buildTimeGroup, "", scalars},
		{buildTimeGroup, "args:", showEach(install.Args)},
		{buildTimeGroup, "after:", showEach(install.After)},
		{buildTimeGroup, "bases:", showEach(build.Bases)},
		{buildTimeGroup, "apt packages:", showEach(build.AptPackages)},
		{networkGroup, "", showEach(run.AllowedHosts)},
		{credentialsGroup, "", showEach(run.CredentialPresets)},
		{hostFilesGroup, "", stateLines(run.State)},
	}

	var sections []toolSection
	for _, section := range all {
		if len(section.lines) > 0 {
			sections = append(sections, section)
		}
	}
	return sections
}

// sectionsOf returns newTool's sections plus empty ones for keys only oldTool has, so their lines show as removed.
func sectionsOf(oldTool, newTool agenticrc.Tool) []toolSection {
	sections := toolSections(newTool)
	present := make(map[string]bool, len(sections))
	for _, section := range sections {
		present[section.key()] = true
	}
	for _, section := range toolSections(oldTool) {
		if !present[section.key()] {
			sections = append(sections, toolSection{group: section.group, label: section.label})
		}
	}
	return sections
}

// sectionLines returns tool's section lines by key.
func sectionLines(tool agenticrc.Tool) map[string][]string {
	sections := toolSections(tool)
	byKey := make(map[string][]string, len(sections))
	for _, section := range sections {
		byKey[section.key()] = section.lines
	}
	return byKey
}

// stateLines renders each state dir as `name -> container path`.
func stateLines(states []agenticrc.ToolState) []string {
	lines := make([]string, 0, len(states))
	for _, state := range states {
		lines = append(lines, showText(state.Name)+" -> "+showText(state.Path))
	}
	return lines
}

// showEach renders each value with showText.
func showEach(values []string) []string {
	lines := make([]string, 0, len(values))
	for _, value := range values {
		lines = append(lines, showText(value))
	}
	return lines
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
