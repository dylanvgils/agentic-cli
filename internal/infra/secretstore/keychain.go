package secretstore

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"

	"github.com/godbus/dbus/v5"
	"github.com/zalando/go-keyring"
)

// errNoSuchLogonSession is Windows' ERROR_NO_SUCH_LOGON_SESSION: the logon session has no credential store.
const errNoSuchLogonSession = syscall.Errno(1312)

// systemKeychain stores secrets in the OS keychain through go-keyring, under service.
type systemKeychain struct {
	service string
}

// noKeychainError wraps a keychain error meaning no keychain service exists, as opposed to one that refused.
type noKeychainError struct {
	err error
}

// Error returns the wrapped error's message.
func (e noKeychainError) Error() string {
	return e.err.Error()
}

// Unwrap returns the wrapped error.
func (e noKeychainError) Unwrap() error {
	return e.err
}

// Set stores value under name; a missing keychain service gives a noKeychainError.
func (k systemKeychain) Set(name string, value []byte) error {
	err := keyring.Set(k.service, name, string(value))
	if err != nil && keychainMissing(err) {
		return noKeychainError{err: err}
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

// keychainService returns the keychain service of the store in agenticHome, so two homes never share entries.
func keychainService(agenticHome string) string {
	home, err := filepath.Abs(agenticHome)
	if err != nil {
		home = filepath.Clean(agenticHome)
	}
	sum := sha256.Sum256([]byte(home))
	return servicePrefix + hex.EncodeToString(sum[:])[:serviceHashLen]
}

// keychainMissing reports whether a go-keyring error means no keychain service exists, rather than one that refused.
func keychainMissing(err error) bool {
	if errors.Is(err, keyring.ErrUnsupportedPlatform) {
		return true
	}
	if errors.Is(err, keyring.ErrSetDataTooBig) {
		return false
	}
	switch runtime.GOOS {
	case "darwin":
		// The login keychain always exists; every error from the security tool is a refusal
		return false
	case "windows":
		return errors.Is(err, errNoSuchLogonSession)
	default:
		return secretServiceMissing(err)
	}
}

// secretServiceMissing reports whether a Secret Service error means there is no session bus or no service on it.
func secretServiceMissing(err error) bool {
	var dbusErr dbus.Error
	if errors.As(err, &dbusErr) {
		name := dbusErr.Name
		return name == "org.freedesktop.DBus.Error.ServiceUnknown" ||
			name == "org.freedesktop.DBus.Error.NameHasNoOwner" ||
			strings.HasPrefix(name, "org.freedesktop.DBus.Error.Spawn.")
	}

	// go-keyring returns untyped errors both for a missing session bus and a dismissed unlock prompt; only the first
	// fails to connect again
	_, connErr := dbus.SessionBus()
	return connErr != nil
}
