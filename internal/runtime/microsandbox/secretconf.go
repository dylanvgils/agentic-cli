package microsandbox

import (
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/template"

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
	entries := make([]secretEntry, 0, len(creds))
	for _, cred := range creds {
		entries = append(entries, secretEntry{Name: cred.Name, Placeholder: placeholders[cred.Name], Hosts: cred.Hosts, Headers: cred.Headers})
	}

	var b strings.Builder
	if err := secretConfTmpl.Execute(&b, entries); err != nil {
		return "", fmt.Errorf("render msb secret file: %w", err)
	}

	f, err := sandbox.CreateRunFile(id, secretConfName)
	if err != nil {
		return "", fmt.Errorf("create msb secret file: %w", err)
	}
	defer func() { _ = f.Close() }()

	if _, err := f.WriteString(b.String()); err != nil {
		_ = os.Remove(f.Name())
		return "", fmt.Errorf("write msb secret file: %w", err)
	}
	return f.Name(), nil
}

// secretConfPath returns run id's --secret-conf file.
func secretConfPath(id sandbox.RunID) string {
	return filepath.Join(sandbox.RunTempDir(id), secretConfName)
}
