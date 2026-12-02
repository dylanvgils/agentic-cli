package secretstore

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/infra/hostfs"
	"github.com/godbus/dbus/v5"
	"github.com/zalando/go-keyring"
)

// errNoKeychain marks an error meaning there is no keychain, not a refusal.
var errNoKeychain = errors.New("keychain unavailable")

// validID matches a store's keychain ID.
var validID = regexp.MustCompile(`^[0-9a-f]{16}$`)

// systemKeychain stores secrets in the OS keychain through go-keyring, under service.
type systemKeychain struct {
	service string
}

// Set stores value under name; an error wraps errNoKeychain when no keychain exists.
func (k systemKeychain) Set(name string, value []byte) error {
	err := keyring.Set(k.service, name, string(value))
	if err != nil && keychainMissing(err) {
		return fmt.Errorf("%w (%w)", errNoKeychain, err)
	}
	return err
}

// Get returns name's value.
func (k systemKeychain) Get(name string) ([]byte, error) {
	value, err := keyring.Get(k.service, name)
	if err != nil {
		return nil, err
	}
	return []byte(value), nil
}

// Delete removes name's value; one that is already gone counts as removed.
func (k systemKeychain) Delete(name string) error {
	err := keyring.Delete(k.service, name)
	if errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	return err
}

// readService returns the keychain service from the ID in dir; empty when the store has none yet.
func readService(dir string) (string, error) {
	path := filepath.Join(dir, idFile)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read keychain id: %w", err)
	}

	id := strings.TrimSpace(string(data))
	if !validID.MatchString(id) {
		return "", fmt.Errorf("invalid keychain id in %s", path)
	}
	return servicePrefix + id, nil
}

// createService writes a random keychain ID to dir and returns its service.
func createService(dir string) (string, error) {
	raw := make([]byte, idBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	id := hex.EncodeToString(raw)

	if err := hostfs.Private.MkdirAll(dir); err != nil {
		return "", fmt.Errorf("create secret store: %w", err)
	}
	if err := hostfs.Private.ReplaceFile(filepath.Join(dir, idFile), []byte(id)); err != nil {
		return "", fmt.Errorf("write keychain id: %w", err)
	}
	return servicePrefix + id, nil
}

// keychainMissing reports whether err means there is no keychain; macOS and Windows always have one.
func keychainMissing(err error) bool {
	if errors.Is(err, keyring.ErrUnsupportedPlatform) {
		return true
	}
	if runtime.GOOS == "darwin" || runtime.GOOS == "windows" {
		return false
	}

	var dbusErr dbus.Error
	if errors.As(err, &dbusErr) {
		return dbusErr.Name == "org.freedesktop.DBus.Error.ServiceUnknown"
	}
	// Untyped error: a missing session bus fails again, a dismissed unlock doesn't
	_, connErr := dbus.SessionBus()
	return connErr != nil
}
