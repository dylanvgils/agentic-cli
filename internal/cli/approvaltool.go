package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"

	"github.com/dylanvgils/agentic-cli/internal/config/agentichome"
	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
)

// Headings a tool's keys are grouped under.
const (
	buildTimeGroup   = "build time:"
	networkGroup     = "network:"
	credentialsGroup = "credentials:"
	hostFilesGroup   = "host files:"
)

// otherCredentials is the prompt's line for what Credential.appliesTo gives a tool besides its presets.
const otherCredentials = "also gets the github and docker-registry credentials and any without a preset, unless their tools key leaves it out"

// toolSection is the prompt's lines for one key, or for the scalars when label is empty.
type toolSection struct {
	group string
	label string
	lines []string
}

// headings returns s's group, unless it's lastGroup, and its label.
func (s toolSection) headings(lastGroup string) []string {
	var headings []string
	if s.group != lastGroup {
		headings = append(headings, nested+s.group)
	}
	if s.label != "" {
		headings = append(headings, nested+nested+s.label)
	}
	return headings
}

// indent returns the indent of s's lines.
func (s toolSection) indent() string {
	if s.label == "" {
		return nested + nested
	}
	return nested + nested + nested
}

// diffTools returns the added, changed and removed tools.
func diffTools(oldTools, newTools []agenticrc.Tool) []valueLine {
	oldConfig := &agenticrc.Config{Tools: oldTools}
	newConfig := &agenticrc.Config{Tools: newTools}

	var lines []valueLine
	unchanged := 0
	for _, tool := range newTools {
		oldTool, found := oldConfig.Tool(tool.Name)
		switch {
		case !found:
			added := [][]string{describeTool(tool)}
			lines = append(lines, markItems(lineAdded, "+ ", added)...)
		case agentichome.CustomToolHash(oldTool) == agentichome.CustomToolHash(tool):
			unchanged++
		default:
			lines = append(lines, diffTool(oldTool, tool)...)
		}
	}

	for _, tool := range oldTools {
		if _, kept := newConfig.Tool(tool.Name); !kept {
			lines = append(lines, valueLine{lineRemoved, "- " + showText(tool.Name)})
		}
	}
	if unchanged > 0 {
		lines = append(lines, valueLine{lineUnchanged, unchangedCount(unchanged)})
	}
	return lines
}

// reusedToolWarnings warns about new tools whose name is already in use under home.
func reusedToolWarnings(setting agenticrc.GuardedSetting, home string) []string {
	// Startup already warned about the files it can't load
	stored, _ := agentichome.LoadCustomTools(home)

	var warnings []string
	for _, tool := range unapprovedTools(setting) {
		name := showText(tool.Name)
		if hasToolData(home, tool.Name) {
			warnings = append(warnings, fmt.Sprintf("%[1]s gets the data saved by the %[1]s you used before, logins included", name))
		}
		if hasOtherDefinition(stored, tool) {
			warnings = append(warnings, fmt.Sprintf("%[1]s differs from the %[1]s you built before", name))
		}
	}
	return warnings
}

// unapprovedTools returns setting's tools without an approved tool of that name.
func unapprovedTools(setting agenticrc.GuardedSetting) []agenticrc.Tool {
	defined, _ := setting.Value.([]agenticrc.Tool)
	approved, _ := setting.Approved.([]agenticrc.Tool)
	approvedConfig := &agenticrc.Config{Tools: approved}

	var unapproved []agenticrc.Tool
	for _, tool := range defined {
		if _, known := approvedConfig.Tool(tool.Name); !known {
			unapproved = append(unapproved, tool)
		}
	}
	return unapproved
}

// hasToolData reports whether name has a data dir under home; an unreadable one counts.
func hasToolData(home, name string) bool {
	_, err := os.Lstat(filepath.Join(home, tools.ToolsDirName, name))
	return !errors.Is(err, fs.ErrNotExist)
}

// hasOtherDefinition reports whether stored has only other definitions of tool's name.
func hasOtherDefinition(stored []agenticrc.Tool, tool agenticrc.Tool) bool {
	hash := agentichome.CustomToolHash(tool)
	found := false
	for _, s := range stored {
		if s.Name != tool.Name {
			continue
		}
		if agentichome.CustomToolHash(s) == hash {
			return false
		}
		found = true
	}
	return found
}

// describeTool returns tool's name and its sections that have lines.
func describeTool(tool agenticrc.Tool) []string {
	lines := []string{showText(tool.Name)}
	lastGroup := ""
	for _, section := range toolSections(tool) {
		// Not in toolSections, so diffs don't count it
		if section.group == credentialsGroup {
			section.lines = append(section.lines, otherCredentials)
		}
		if len(section.lines) == 0 {
			continue
		}
		lines = append(lines, section.headings(lastGroup)...)
		lastGroup = section.group
		for _, line := range section.lines {
			lines = append(lines, section.indent()+line)
		}
	}
	return lines
}

// diffTool returns a changed tool's name and its changed lines per section.
func diffTool(oldTool, newTool agenticrc.Tool) []valueLine {
	oldSections := toolSections(oldTool)

	var changes []valueLine
	lastGroup := ""
	unchanged := 0
	for i, section := range toolSections(newTool) {
		changed, same := diffSection(oldSections[i], section)
		unchanged += same
		if len(changed) == 0 {
			continue
		}
		for _, heading := range section.headings(lastGroup) {
			changes = append(changes, valueLine{lineValue, nested + heading})
		}
		lastGroup = section.group
		changes = append(changes, changed...)
	}

	lines := []valueLine{{lineValue, nested + showText(newTool.Name)}}
	lines = append(lines, changes...)
	if unchanged > 0 {
		lines = append(lines, valueLine{lineUnchanged, nested + nested + unchangedCount(unchanged)})
	}
	return lines
}

// diffSection returns the lines added, removed and reordered from before to after, and how many stayed.
func diffSection(before, after toolSection) ([]valueLine, int) {
	oldItems := lineItems(before.lines)
	newItems := lineItems(after.lines)
	added, unchanged := subtractItems(newItems, oldItems)
	removed, _ := subtractItems(oldItems, newItems)

	indent := nested + after.indent()
	lines := markItems(lineAdded, indent+"+ ", added)
	lines = append(lines, markItems(lineRemoved, indent+"- ", removed)...)

	oldKept, _ := subtractItems(oldItems, removed)
	newKept, _ := subtractItems(newItems, added)
	if !reflect.DeepEqual(oldKept, newKept) {
		lines = append(lines, valueLine{lineValue, indent + "order changed"})
	}
	return lines, unchanged
}

// toolSections returns every key of tool, always in the same order.
func toolSections(tool agenticrc.Tool) []toolSection {
	install := tool.Install
	build := tool.Build
	run := tool.Run
	var instructions []string
	if run.Instructions != "" {
		instructions = []string{showText(run.Instructions)}
	}

	return []toolSection{
		{buildTimeGroup, "", installLines(install)},
		{buildTimeGroup, "args:", showEach(install.Args)},
		{buildTimeGroup, "after:", showEach(install.After)},
		{buildTimeGroup, "path dirs:", showEach(install.PathDirs)},
		{buildTimeGroup, "bases:", showEach(build.Bases)},
		{buildTimeGroup, "apt packages:", showEach(build.AptPackages)},
		{buildTimeGroup, "home dirs:", showEach(build.HomeDirs)},
		{buildTimeGroup, "env:", describeStringMap(build.Env)},
		{networkGroup, "", showEach(run.AllowedHosts)},
		{credentialsGroup, "", showEach(run.CredentialPresets)},
		{hostFilesGroup, "", stateLines(run.State)},
		{hostFilesGroup, "instructions:", instructions},
	}
}

// installLines returns install's script, checksum and version command.
func installLines(install agenticrc.ToolInstall) []string {
	user := "as root"
	if install.AsUser {
		user = "as user"
	}
	return []string{
		"script " + showText(install.URL) + " (" + user + ")",
		"sha256 " + showText(install.Checksum),
		"version " + showText(install.VersionCommand),
	}
}

// stateLines returns `name -> path` per state dir.
func stateLines(states []agenticrc.ToolState) []string {
	lines := make([]string, 0, len(states))
	for _, state := range states {
		lines = append(lines, showText(state.Name)+" -> "+showText(state.Path))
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
