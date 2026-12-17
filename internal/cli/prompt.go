package cli

import (
	"bytes"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams"
	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
	"github.com/dylanvgils/agentic-cli/internal/infra/pager"
)

// ttyPrompter asks on the terminal; without one it refuses with a hint.
type ttyPrompter struct {
	terminal bool
	home     string // agentic data dir, to warn about a tool name in use
}

// newTTYPrompter returns a ttyPrompter for the default In.
func newTTYPrompter() ttyPrompter {
	return ttyPrompter{
		terminal: iostreams.IsTerminal(),
		home:     toolHome,
	}
}

// TrustDir asks whether to trust dir.
func (p ttyPrompter) TrustDir(dir string) error {
	if !p.terminal {
		return fmt.Errorf("directory %s is not trusted; run interactively or pass --trust-dir to approve", describeDir(dir))
	}

	logging.Promptf("trust directory %s? [y/N] ", describeDir(dir))
	if !confirmed() {
		return fmt.Errorf("directory not trusted")
	}

	return nil
}

// ApproveSettings pages a layer's changed settings and errors unless approved.
func (p ttyPrompter) ApproveSettings(layer agenticrc.Layer, changed []agenticrc.GuardedSetting) error {
	if !p.terminal {
		return fmt.Errorf("settings in %s that reach outside the container or into its image changed (%s); run interactively to approve them", layer.Path, settingKeys(changed))
	}

	var buf bytes.Buffer
	log := logging.Default().To(&buf)
	log.Infof("%s has changed settings that reach outside the container.", showText(layer.Path))
	log.Info("the agent can edit this file - approve only changes you made.")
	// On top and unindented, so a tool file can't hide or fake them
	for _, setting := range changed {
		showReusedTools(log, setting, p.home)
	}
	for _, setting := range changed {
		showSetting(log, setting)
	}

	if err := pager.Show(iostreams.Default(), buf.String()); err != nil {
		return fmt.Errorf("settings in %s not approved: %w", layer.Path, err)
	}

	logging.Blank()
	logging.Prompt("apply these settings? [y/N] ")
	if !confirmed() {
		return fmt.Errorf("settings in %s not approved", layer.Path)
	}

	return nil
}

// OfferToolUpdate asks whether to apply a tool update; without a terminal it suggests `agentic update <tool>`.
func (p ttyPrompter) OfferToolUpdate(tool, installed, latest string) bool {
	question := fmt.Sprintf("%s update available: %s (current: %s) - update now?", tool, latest, installed)
	hint := fmt.Sprintf("%s update available: %s (current: %s) - run: agentic update %s", tool, latest, installed, tool)
	return p.ask(question, hint)
}

// OfferUpgrade asks whether to upgrade agentic; without a terminal it suggests `agentic upgrade`.
func (p ttyPrompter) OfferUpgrade(installed, latest string) bool {
	question := fmt.Sprintf("new release available: %s (current: %s) - update now?", latest, installed)
	hint := fmt.Sprintf("new release available: %s (current: %s) - run: agentic upgrade", latest, installed)
	return p.ask(question, hint)
}

// ConfirmAquaUpdate asks before writing aqua package updates; without a terminal it writes nothing.
func (p ttyPrompter) ConfirmAquaUpdate() bool {
	return p.ask("write these updates?", "wrote nothing - run: agentic aqua update --yes to write the updates")
}

// ConfirmCachePrune asks before clearing Docker's build cache; without a terminal it keeps it.
func (p ttyPrompter) ConfirmCachePrune() bool {
	return p.ask(
		"clear Docker's unused build cache, including builds outside agentic?",
		"kept the build cache - run: agentic prune --force to clear it",
	)
}

// ConfirmDataRemove asks before removing toolNames' data; without a terminal it removes nothing.
func (p ttyPrompter) ConfirmDataRemove(toolNames []string) bool {
	question := fmt.Sprintf("remove the data of %s, including logins and sessions?", strings.Join(toolNames, ", "))
	return p.ask(question, "removed nothing - run with --force to remove the data")
}

// ConfirmSecretReplace asks before replacing secret name; without a terminal it refuses.
func (p ttyPrompter) ConfirmSecretReplace(name string) bool {
	question := fmt.Sprintf("secret %s exists - replace it?", name)
	return p.ask(question, "")
}

// ConfirmSecretPrune asks before removing every stored secret; without a terminal it refuses.
func (p ttyPrompter) ConfirmSecretPrune() bool {
	return p.ask("remove every stored secret?", "")
}

// ask prompts question with a y/N choice; without a terminal it logs hint, if any, and declines.
func (p ttyPrompter) ask(question, hint string) bool {
	if !p.terminal {
		if hint != "" {
			logging.Info(hint)
		}
		return false
	}

	logging.Prompt(question + " [y/N] ")
	return confirmed()
}

// showReusedTools writes setting's reusedToolWarnings.
func showReusedTools(log *logging.Logger, setting agenticrc.GuardedSetting, home string) {
	for _, warning := range reusedToolWarnings(setting, home) {
		log.Warn(warning)
	}
}

// showSetting writes a changed setting's key, effect and value lines.
func showSetting(log *logging.Logger, setting agenticrc.GuardedSetting) {
	key, effect, lines := describeSetting(setting)
	log.Blank()
	log.StepNote(key, effect)
	for _, line := range lines {
		showLine(log, line)
	}
}

// showLine writes a value line, colored by its kind.
func showLine(log *logging.Logger, line valueLine) {
	text := nested + line.text
	switch line.kind {
	case lineAdded:
		log.Added(text)
	case lineRemoved:
		log.Removed(text)
	case lineUnchanged:
		log.Dimmed(text)
	default:
		log.Detail(text)
	}
}

// confirmed reports whether the next input line is y or Y.
func confirmed() bool {
	// Read byte by byte so a later prompt still gets its own line
	var line []byte
	buf := make([]byte, 1)
	for {
		n, err := iostreams.Default().In.Read(buf)
		if n == 1 && buf[0] != '\n' {
			line = append(line, buf[0])
		}
		if (n == 1 && buf[0] == '\n') || err != nil {
			break
		}
	}

	answer := strings.TrimSpace(string(line))
	return answer == "y" || answer == "Y"
}

// describeDir adds where dir really leads when it goes through a symlink, e.g. a link the agent planted.
func describeDir(dir string) string {
	if resolved, err := filepath.EvalSymlinks(dir); err == nil && resolved != dir {
		return dir + " (-> " + resolved + ")"
	}
	return dir
}
