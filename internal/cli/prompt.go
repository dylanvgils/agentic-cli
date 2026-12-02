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
}

// newTTYPrompter returns a ttyPrompter for the default In.
func newTTYPrompter() ttyPrompter {
	return ttyPrompter{terminal: iostreams.IsTerminal()}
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
	for _, setting := range changed {
		key, effect, lines := describeSetting(setting)
		log.Blank()
		log.StepNote(key, effect)
		for _, line := range lines {
			showLine(log, line)
		}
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
	if !p.terminal {
		logging.Infof("%s update available: %s (current: %s) - run: agentic update %s", tool, latest, installed, tool)
		return false
	}

	logging.Promptf("%s update available: %s (current: %s) - update now? [y/N] ", tool, latest, installed)
	return confirmed()
}

// OfferUpgrade asks whether to upgrade agentic; without a terminal it suggests `agentic upgrade`.
func (p ttyPrompter) OfferUpgrade(installed, latest string) bool {
	if !p.terminal {
		logging.Infof("new release available: %s (current: %s) - run: agentic upgrade", latest, installed)
		return false
	}

	logging.Promptf("new release available: %s (current: %s) - update now? [y/N] ", latest, installed)
	return confirmed()
}

// ConfirmAquaUpdate asks before writing aqua package updates; without a terminal it writes nothing.
func (p ttyPrompter) ConfirmAquaUpdate() bool {
	if !p.terminal {
		logging.Info("wrote nothing - run: agentic aqua update --yes to write the updates")
		return false
	}

	logging.Prompt("write these updates? [y/N] ")
	return confirmed()
}

// ConfirmCachePrune asks before clearing Docker's build cache; without a terminal it keeps it.
func (p ttyPrompter) ConfirmCachePrune() bool {
	if !p.terminal {
		logging.Info("kept the build cache - run: agentic prune --force to clear it")
		return false
	}

	logging.Prompt("clear Docker's unused build cache, including builds outside agentic? [y/N] ")
	return confirmed()
}

// ConfirmSecretReplace asks before replacing secret name; without a terminal it refuses.
func (p ttyPrompter) ConfirmSecretReplace(name string) bool {
	if !p.terminal {
		return false
	}

	logging.Promptf("secret %s exists - replace it? [y/N] ", name)
	return confirmed()
}

// ConfirmSecretPrune asks before removing every stored secret; without a terminal it refuses.
func (p ttyPrompter) ConfirmSecretPrune() bool {
	if !p.terminal {
		return false
	}

	logging.Prompt("remove every stored secret? [y/N] ")
	return confirmed()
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
