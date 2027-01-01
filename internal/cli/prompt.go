package cli

import (
	"bytes"
	"cmp"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams"
	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
	"github.com/dylanvgils/agentic-cli/internal/infra/pager"
	"github.com/spf13/cobra"
)

// removeAction names what --yes does in the error of a remove question without a terminal.
const removeAction = "remove them"

// ttyPrompter asks on the terminal; without one it refuses with a hint.
type ttyPrompter struct {
	terminal bool
	yes      bool   // answers yes to every Confirm question
	update   bool   // approved build settings are for an update
	home     string // agentic data dir, to warn about a tool name in use
}

// newTTYPrompter returns a ttyPrompter for the default In.
func newTTYPrompter() ttyPrompter {
	return ttyPrompter{
		terminal: iostreams.IsTerminal(),
		home:     toolHome,
	}
}

// newUpdatePrompter returns a ttyPrompter for a command that can update an image.
func newUpdatePrompter() ttyPrompter {
	prompter := newTTYPrompter()
	prompter.update = true
	return prompter
}

// newConfirmPrompter returns a ttyPrompter that doesn't ask when cmd has --yes.
func newConfirmPrompter(cmd *cobra.Command) ttyPrompter {
	prompter := newTTYPrompter()
	prompter.yes, _ = cmd.Flags().GetBool(yesFlagName)
	return prompter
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
		return unapprovedError(layer, changed)
	}

	var buf bytes.Buffer
	log := logging.Default().To(&buf)
	showChangedFile(log, layer)
	// On top and unindented, so a tool file can't hide or fake them
	for _, setting := range changed {
		showReusedTools(log, setting, p.home)
	}
	for _, setting := range changed {
		showSetting(log, setting)
	}

	path := cmp.Or(layer.Removed, layer.Path)
	if err := pager.Show(iostreams.Default(), buf.String()); err != nil {
		return fmt.Errorf("settings in %s not approved: %w", path, err)
	}

	logging.Blank()
	if p.update && slices.ContainsFunc(changed, isBuildSetting) {
		logging.Info("update may apply only some of the [build] settings; run 'agentic build <tool>' to apply them all")
	}

	logging.Prompt("apply these settings? [y/N] ")
	if !confirmed() {
		return fmt.Errorf("settings in %s not approved", path)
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

// ConfirmAquaUpdate asks before writing aqua package updates.
func (p ttyPrompter) ConfirmAquaUpdate() (bool, error) {
	return p.confirm("write these updates?", "kept the pinned versions", "update them")
}

// ConfirmCachePrune asks before clearing Docker's build cache; without a terminal it keeps it.
func (p ttyPrompter) ConfirmCachePrune() bool {
	return p.yes || p.ask(
		"clear Docker's unused build cache, including builds outside agentic?",
		"kept the build cache - run: agentic prune --"+yesFlagName+" to clear it",
	)
}

// ConfirmDataRemove asks before removing toolNames' data along with their images.
func (p ttyPrompter) ConfirmDataRemove(toolNames []string) (bool, error) {
	question := fmt.Sprintf("remove the data of %s, including logins and sessions?", strings.Join(toolNames, ", "))
	return p.confirm(question, "kept the images and data", removeAction)
}

// ConfirmNamespacePrune asks before removing every image in namespace.
func (p ttyPrompter) ConfirmNamespacePrune(namespace string) (bool, error) {
	question := fmt.Sprintf("remove all images in namespace %q?", namespace)
	kept := fmt.Sprintf("kept the images in namespace %q", namespace)
	return p.confirm(question, kept, removeAction)
}

// ConfirmSecretReplace asks before replacing secret name.
func (p ttyPrompter) ConfirmSecretReplace(name string) (bool, error) {
	question := fmt.Sprintf("secret %s exists - replace it?", name)
	return p.confirm(question, "kept secret "+name, "replace it")
}

// ConfirmSecretPrune asks before removing every stored secret.
func (p ttyPrompter) ConfirmSecretPrune() (bool, error) {
	return p.confirm("remove every stored secret?", "kept the stored secrets", removeAction)
}

// ConfirmVolumeRemove asks before removing every volume, listing their labels above the question.
func (p ttyPrompter) ConfirmVolumeRemove(labels []string) (bool, error) {
	if p.terminal && !p.yes {
		logging.Info("volumes to remove:")
		for _, label := range labels {
			logging.Detail(label)
		}
	}

	return p.confirm("remove all agentic-managed volumes?", "kept the volumes", removeAction)
}

// confirm asks question unless --yes: a no logs kept, no terminal is an error naming action.
func (p ttyPrompter) confirm(question, kept, action string) (bool, error) {
	if p.yes {
		return true, nil
	}
	if !p.terminal {
		return false, fmt.Errorf("%s; pass --%s to %s", kept, yesFlagName, action)
	}

	logging.Prompt(question + " [y/N] ")
	if !confirmed() {
		logging.Info(kept)
		return false, nil
	}

	return true, nil
}

// ask prompts question with a y/N choice; without a terminal it logs hint and declines.
func (p ttyPrompter) ask(question, hint string) bool {
	if !p.terminal {
		logging.Info(hint)
		return false
	}

	logging.Prompt(question + " [y/N] ")
	return confirmed()
}

// isBuildSetting reports whether only building an image reads setting.
func isBuildSetting(setting agenticrc.GuardedSetting) bool {
	return setting.Phase == agenticrc.PhaseBuild
}

// unapprovedError returns the error for layer's changed settings without a terminal.
func unapprovedError(layer agenticrc.Layer, changed []agenticrc.GuardedSetting) error {
	keys := settingKeys(changed)
	if layer.Removed != "" {
		return fmt.Errorf("%s is gone, which changes settings that reach outside the container or into its image (%s); run interactively to approve this", layer.Removed, keys)
	}
	return fmt.Errorf("settings in %s that reach outside the container or into its image changed (%s); run interactively to approve them", layer.Path, keys)
}

// showChangedFile writes which file of layer changed or is gone.
func showChangedFile(log *logging.Logger, layer agenticrc.Layer) {
	if layer.Removed != "" {
		log.Infof("%s is gone, which changes settings that reach outside the container.", showText(layer.Removed))
		log.Info("the agent can remove this file - approve only changes you made.")
		return
	}

	log.Infof("%s has changed settings that reach outside the container.", showText(layer.Path))
	log.Info("the agent can edit this file - approve only changes you made.")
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
