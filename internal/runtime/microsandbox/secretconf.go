package microsandbox

import (
	"embed"
	"fmt"
	"path/filepath"
	"strings"
	"text/template"

	"github.com/dylanvgils/agentic-cli/internal/network/proxy"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

const (
	// dryRunSecretConfPlaceholder stands in for the unwritten secret file in dry-run output.
	dryRunSecretConfPlaceholder = "<secret file>"

	// secretConfName is the --secret-conf file in the run temp dir.
	secretConfName = "msb-secrets.yaml"
)

// templateFS holds the msb conf file templates.
//
//go:embed templates/*.yaml
var templateFS embed.FS

// secretConfTmpl renders the --secret-conf file from secretEntry values.
var secretConfTmpl = template.Must(template.New("secrets.yaml").
	Funcs(template.FuncMap{"lower": strings.ToLower}).
	ParseFS(templateFS, "templates/secrets.yaml"))

// secretEntry is one credential in the --secret-conf file.
type secretEntry struct {
	Name        string
	Placeholder string
	Hosts       []string
	Headers     []string
}

// newPlaceholders returns a random placeholder per credential name, in its format.
func newPlaceholders(creds []sandbox.Credential) (map[string]string, error) {
	placeholders := make(map[string]string, len(creds))
	for _, cred := range creds {
		placeholder, err := sandbox.NewPlaceholder(cred.Format)
		if err != nil {
			return nil, err
		}
		placeholders[cred.Name] = placeholder
	}
	return placeholders, nil
}

// writeSecretConf writes the --secret-conf file for creds; values are ${NAME} refs, never secrets.
func writeSecretConf(id sandbox.RunID, creds []sandbox.Credential, placeholders map[string]string) (string, error) {
	var b strings.Builder
	if err := secretConfTmpl.Execute(&b, secretEntries(creds, placeholders)); err != nil {
		return "", fmt.Errorf("render msb secret file: %w", err)
	}

	path, err := sandbox.WriteRunFile(id, secretConfName, b.String())
	if err != nil {
		return "", fmt.Errorf("write msb secret file: %w", err)
	}
	return path, nil
}

// secretEntries pairs each credential with its placeholder and normalized hosts for the secret file.
func secretEntries(creds []sandbox.Credential, placeholders map[string]string) []secretEntry {
	entries := make([]secretEntry, 0, len(creds))
	for _, cred := range creds {
		hostsOnly := []proxy.Credential{{Hosts: cred.Hosts}}
		entries = append(entries, secretEntry{
			Name:        cred.Name,
			Placeholder: placeholders[cred.Name],
			Hosts:       proxy.CredentialHosts(hostsOnly),
			Headers:     cred.Headers,
		})
	}
	return entries
}

// secretConfPath returns where writeSecretConf puts run id's file; only tests need it.
func secretConfPath(id sandbox.RunID) string {
	return filepath.Join(sandbox.RunTempDir(id), secretConfName)
}
