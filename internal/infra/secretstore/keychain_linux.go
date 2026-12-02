package secretstore

import (
	"bytes"
	"fmt"
	"os/exec"
	"strings"
)

// secretTool is the Secret Service (GNOME Keyring, KWallet) helper from libsecret.
const secretTool = "secret-tool"

// systemKeychain stores secrets in the Secret Service through secret-tool, values on stdin and stdout only.
type systemKeychain struct{}

// SystemKeychain returns the OS keychain.
func SystemKeychain() Keychain {
	return systemKeychain{}
}

// Available reports whether secret-tool is installed; a missing Secret Service shows up as a Set error.
func (systemKeychain) Available() bool {
	_, err := exec.LookPath(secretTool)
	return err == nil
}

// Set stores value under name.
func (systemKeychain) Set(name string, value []byte) error {
	args := append([]string{"store", "--label=" + service + " " + name}, attributes(name)...)
	_, err := runSecretTool(value, args...)
	return err
}

// Get returns name's value.
func (systemKeychain) Get(name string) ([]byte, error) {
	args := append([]string{"lookup"}, attributes(name)...)
	out, err := runSecretTool(nil, args...)
	if err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("not in the keychain")
	}
	return out, nil
}

// Delete removes name's value.
func (systemKeychain) Delete(name string) error {
	args := append([]string{"clear"}, attributes(name)...)
	_, err := runSecretTool(nil, args...)
	return err
}

// attributes returns the secret-tool attributes that identify name.
func attributes(name string) []string {
	return []string{
		"service",
		service,
		"account",
		name,
	}
}

// runSecretTool runs secret-tool with stdin and returns its stdout, adding its stderr to an error.
func runSecretTool(stdin []byte, args ...string) ([]byte, error) {
	cmd := exec.Command(secretTool, args...) // NOSONAR - the user's own secret-tool from PATH is intended
	cmd.Stdin = bytes.NewReader(stdin)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	out, err := cmd.Output()
	if err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return nil, fmt.Errorf("%s: %s", secretTool, msg)
		}
		return nil, fmt.Errorf("%s: %w", secretTool, err)
	}
	return out, nil
}
