package agentichome

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/infra/hostfs"
)

// CustomInstallsDirName is the subdirectory under $AGENTIC_HOME holding custom installs by content hash.
const CustomInstallsDirName = "custom-installs"

// CustomInstallsHash returns the content hash an image records for installs; empty when there are none.
func CustomInstallsHash(installs []agenticrc.CustomInstall) string {
	if len(installs) == 0 {
		return ""
	}

	data, err := json.Marshal(installs)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// SaveCustomInstalls stores installs by CustomInstallsHash, unless already stored.
func SaveCustomInstalls(toolHome string, installs []agenticrc.CustomInstall) error {
	hash := CustomInstallsHash(installs)
	if hash == "" {
		return nil
	}
	if _, ok := LoadCustomInstalls(toolHome, hash); ok {
		return nil
	}

	store := customInstallsStore(toolHome)
	return store.save(hash, installs)
}

// StoredCustomInstalls returns the sorted hashes of the stored installs.
func StoredCustomInstalls(toolHome string) ([]string, error) {
	store := customInstallsStore(toolHome)
	return store.hashes()
}

// LoadCustomInstalls returns the installs stored under hash; ok is false when the file is missing or its content doesn't match hash.
func LoadCustomInstalls(toolHome, hash string) (installs []agenticrc.CustomInstall, ok bool) {
	if !validContentHash.MatchString(hash) {
		return nil, false
	}

	store := customInstallsStore(toolHome)
	path := store.path(hash)
	installs, err := hostfs.LoadJSON[[]agenticrc.CustomInstall](path)
	if err != nil {
		return nil, false
	}
	if CustomInstallsHash(installs) != hash {
		return nil, false
	}
	return installs, true
}

// RemoveCustomInstalls deletes the installs stored under hash, if any.
func RemoveCustomInstalls(toolHome, hash string) error {
	store := customInstallsStore(toolHome)
	return store.remove(hash)
}

func customInstallsStore(toolHome string) hashStore {
	return newHashStore(toolHome, CustomInstallsDirName)
}
