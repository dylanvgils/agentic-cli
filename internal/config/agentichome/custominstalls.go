package agentichome

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/infra/hostfs"
)

// CustomInstallsDirName is the subdirectory under $AGENTIC_HOME holding custom installs by content hash.
const CustomInstallsDirName = "custom-installs"

// validContentHash is a hex SHA-256, the name of a stored file.
var validContentHash = regexp.MustCompile(`^[0-9a-f]{64}$`)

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

// SaveCustomInstalls stores installs under toolHome by CustomInstallsHash, so `agentic update` can rebuild them later; a no-op without installs.
func SaveCustomInstalls(toolHome string, installs []agenticrc.CustomInstall) error {
	hash := CustomInstallsHash(installs)
	if hash == "" {
		return nil
	}

	path := customInstallsPath(toolHome, hash)
	if _, err := os.Stat(path); err == nil {
		return nil
	}

	data, err := json.MarshalIndent(installs, "", "  ")
	if err != nil {
		return err
	}
	if err := hostfs.Data.MkdirAll(filepath.Dir(path)); err != nil {
		return err
	}
	return hostfs.Data.WriteFile(path, data)
}

// LoadCustomInstalls returns the installs stored under hash; ok is false when the file is missing or its content doesn't match hash.
func LoadCustomInstalls(toolHome, hash string) (installs []agenticrc.CustomInstall, ok bool) {
	if !validContentHash.MatchString(hash) {
		return nil, false
	}

	path := customInstallsPath(toolHome, hash)
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	if err := json.Unmarshal(data, &installs); err != nil {
		return nil, false
	}
	if CustomInstallsHash(installs) != hash {
		return nil, false
	}
	return installs, true
}

// RemoveCustomInstalls deletes the installs stored under hash; a missing file or malformed hash is a no-op.
func RemoveCustomInstalls(toolHome, hash string) error {
	if !validContentHash.MatchString(hash) {
		return nil
	}

	path := customInstallsPath(toolHome, hash)
	err := os.Remove(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func customInstallsPath(toolHome, hash string) string {
	return filepath.Join(toolHome, CustomInstallsDirName, hash+".json")
}
