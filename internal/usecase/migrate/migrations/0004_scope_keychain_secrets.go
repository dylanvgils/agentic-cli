package migrations

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
	"github.com/dylanvgils/agentic-cli/internal/infra/secretstore"
	"github.com/zalando/go-keyring"
)

// legacyKeychainService is the keychain service every agentic home shared before each got its own.
const legacyKeychainService = "agentic"

// legacySecret is a historical snapshot of a secret index entry's fields this migration reads.
type legacySecret struct {
	Name    string `json:"name"`
	Backend string `json:"backend"`
}

// ScopeKeychainSecrets moves the home's keychain secrets from the shared service to its own. A secret it can't move is
// skipped with a warning, so a locked keychain never blocks agentic. Safe to retry after a partial failure.
func ScopeKeychainSecrets(toolHome string) error {
	data, err := os.ReadFile(filepath.Join(toolHome, "secrets", "index.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}

	var secrets []legacySecret
	if err := json.Unmarshal(data, &secrets); err != nil {
		logging.Warnf("skipping keychain secrets: unreadable secret index: %v", err)
		return nil
	}

	service := secretstore.KeychainService(toolHome)
	for _, secret := range secrets {
		if secret.Backend != "keychain" {
			continue
		}
		if err := moveKeychainSecret(secret.Name, service); err != nil {
			logging.Warnf("could not move secret %s to keychain service %s (%v); store it again with: agentic secret set %s", secret.Name, service, err, secret.Name)
		}
	}
	return nil
}

// moveKeychainSecret copies name from the shared keychain service to service and removes the shared copy; a no-op when
// service holds it already.
func moveKeychainSecret(name, service string) error {
	if _, err := keyring.Get(service, name); err == nil {
		return nil
	}

	value, err := keyring.Get(legacyKeychainService, name)
	if err != nil {
		return err
	}
	if err := keyring.Set(service, name, value); err != nil {
		return err
	}
	err = keyring.Delete(legacyKeychainService, name)
	if errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	return err
}
