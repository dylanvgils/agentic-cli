package secretstore

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"os/exec"
	"strings"
)

// securityTool is macOS's keychain command.
const securityTool = "/usr/bin/security"

// systemKeychain stores secrets in the login keychain through security, the value only ever on its stdin.
type systemKeychain struct{}

// SystemKeychain returns the OS keychain.
func SystemKeychain() Keychain {
	return systemKeychain{}
}

// Available reports true: security ships with macOS.
func (systemKeychain) Available() bool {
	return true
}

// Set stores value under name, hex-encoded in a `security -i` command on stdin so it never shows in the process list.
func (systemKeychain) Set(name string, value []byte) error {
	_, err := runSecurity([]byte(addCommand(name, value)), "-i")
	return err
}

// Get returns name's value.
func (systemKeychain) Get(name string) ([]byte, error) {
	out, err := runSecurity(nil, "find-generic-password", "-s", service, "-a", name, "-w")
	if err != nil {
		return nil, err
	}
	return bytes.TrimRight(out, "\n"), nil
}

// Delete removes name's value.
func (systemKeychain) Delete(name string) error {
	_, err := runSecurity(nil, "delete-generic-password", "-s", service, "-a", name)
	return err
}

// addCommand returns the `security -i` line that adds or updates name with value, hex-encoded so no quoting is needed.
func addCommand(name string, value []byte) string {
	return fmt.Sprintf("add-generic-password -U -s %s -a %s -X %s\n", service, name, hex.EncodeToString(value))
}

// runSecurity runs security with stdin and returns its stdout, adding its stderr to an error.
func runSecurity(stdin []byte, args ...string) ([]byte, error) {
	cmd := exec.Command(securityTool, args...)
	cmd.Stdin = bytes.NewReader(stdin)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	out, err := cmd.Output()
	if err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return nil, fmt.Errorf("security: %s", msg)
		}
		return nil, fmt.Errorf("security: %w", err)
	}
	return out, nil
}
