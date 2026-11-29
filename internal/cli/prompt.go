package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams"
	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
	"github.com/dylanvgils/agentic-cli/internal/infra/pager"
)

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

// ttyPrompter asks the user on the terminal; without one it refuses with a hint on how to approve instead.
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

// ApproveSettings pages a layer's changed guarded settings and errors unless the user approves them.
func (p ttyPrompter) ApproveSettings(layer agenticrc.Layer, changed []agenticrc.GuardedSetting) error {
	if !p.terminal {
		return fmt.Errorf("settings in %s that reach outside the container or into its image changed (%s); run interactively to approve them", layer.Path, settingKeys(changed))
	}

	var buf bytes.Buffer
	log := logging.Default().To(&buf)
	log.Infof("%s has changed settings that reach outside the container.", showText(layer.Path))
	log.Info("the agent can edit this file - approve only changes you made.")
	for _, setting := range changed {
		key, effect, values := describeSetting(setting)
		log.Blank()
		log.Step(key)
		log.Note(effect)
		for _, value := range values {
			log.Detail("  " + value)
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

// OfferToolUpdate announces an available tool update and, on a terminal, asks whether to apply it now; otherwise it just suggests `agentic update <tool>`.
func (p ttyPrompter) OfferToolUpdate(tool, installed, latest string) bool {
	if !p.terminal {
		logging.Infof("%s update available: %s (current: %s) - run: agentic update %s", tool, latest, installed, tool)
		return false
	}

	logging.Promptf("%s update available: %s (current: %s) - update now? [y/N] ", tool, latest, installed)
	return confirmed()
}

// OfferUpgrade announces a newer agentic release and, on a terminal, asks whether to upgrade now; otherwise it just suggests `agentic upgrade`.
func (p ttyPrompter) OfferUpgrade(installed, latest string) bool {
	if !p.terminal {
		logging.Infof("new release available: %s (current: %s) - run: agentic upgrade", latest, installed)
		return false
	}

	logging.Promptf("new release available: %s (current: %s) - update now? [y/N] ", latest, installed)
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

// describeCredential says where a secret is sent, with its source and env vars.
func describeCredential(cred agenticrc.Credential) (string, []string) {
	target := "preset " + showText(cred.Preset)
	if cred.Preset == "" {
		target = "header " + showText(cred.Header) + " on " + showAll(cred.Hosts)
	}

	details := []string{"secret " + showText(cred.Secret)}
	if len(cred.Env) > 0 {
		details = append(details, "env "+showAll(cred.Env))
	}
	return target, details
}

// confirmed reads one line from iostreams.Default().In and reports whether it is y or Y.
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

// describeDir adds where dir really leads when it goes through a symlink, e.g. a link the agent planted.
func describeDir(dir string) string {
	if resolved, err := filepath.EvalSymlinks(dir); err == nil && resolved != dir {
		return dir + " (-> " + resolved + ")"
	}
	return dir
}

// describeSetting returns setting's key, effect and value lines.
func describeSetting(setting agenticrc.GuardedSetting) (string, string, []string) {
	effect := settingEffects[setting.Key]
	if !setting.IsSet() {
		return setting.Key + " (removed)", effect, nil
	}
	return setting.Key, effect, describeValue(setting.Value)
}

// describeValue renders value as plain lines, nested ones indented.
func describeValue(value any) []string {
	switch value := value.(type) {
	case string:
		return []string{showText(value)}
	case *bool:
		return []string{strconv.FormatBool(*value)}
	case map[string]string:
		var lines []string
		for _, key := range slices.Sorted(maps.Keys(value)) {
			lines = append(lines, showText(key)+" = "+showText(value[key]))
		}
		return lines
	case map[string][]string:
		var lines []string
		for _, key := range slices.Sorted(maps.Keys(value)) {
			args := make([]string, len(value[key]))
			for i, arg := range value[key] {
				args[i] = showText(arg)
			}
			lines = append(lines, showText(key)+": "+strings.Join(args, " "))
		}
		return lines
	case agenticrc.CustomInstall:
		lines := []string{showText(value.Name) + ":"}
		for _, command := range value.Run {
			lines = append(lines, "  "+showText(command))
		}
		return lines
	case agenticrc.Credential:
		target, details := describeCredential(value)
		lines := []string{target}
		for _, detail := range details {
			lines = append(lines, "  "+detail)
		}
		return lines
	case agenticrc.Marketplace:
		line := showText(value.Name) + " " + showText(value.URL)
		if len(value.Tools) > 0 {
			line += " (tools " + showAll(value.Tools) + ")"
		}
		return []string{line}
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

// settingKeys returns the keys of settings, comma-separated.
func settingKeys(settings []agenticrc.GuardedSetting) string {
	keys := make([]string, 0, len(settings))
	for _, setting := range settings {
		keys = append(keys, setting.Key)
	}
	return strings.Join(keys, ", ")
}
