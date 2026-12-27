package agentichome

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/infra/hostfs"
)

// storedExt ends every stored file's name.
const storedExt = ".json"

// validContentHash is a hex SHA-256, the name of a stored file.
var validContentHash = regexp.MustCompile(`^[0-9a-f]{64}$`)

// hashStore is a dir of JSON files named by their content hash.
type hashStore struct {
	dir string
}

// newHashStore returns the store in toolHome's subdirectory dirName.
func newHashStore(toolHome, dirName string) hashStore {
	dir := filepath.Join(toolHome, dirName)
	return hashStore{dir: dir}
}

// path returns the file of hash.
func (s hashStore) path(hash string) string {
	return filepath.Join(s.dir, hash+storedExt)
}

// save stores v under hash.
func (s hashStore) save(hash string, v any) error {
	path := s.path(hash)
	return hostfs.Data.SaveJSON(path, v)
}

// hashes returns the sorted hashes of the stored files.
func (s hashStore) hashes() ([]string, error) {
	entries, err := os.ReadDir(s.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	var hashes []string
	for _, entry := range entries {
		hash, isStored := strings.CutSuffix(entry.Name(), storedExt)
		if isStored && !entry.IsDir() && validContentHash.MatchString(hash) {
			hashes = append(hashes, hash)
		}
	}
	return hashes, nil
}

// remove deletes the file of hash; a missing file or malformed hash is a no-op.
func (s hashStore) remove(hash string) error {
	if !validContentHash.MatchString(hash) {
		return nil
	}

	path := s.path(hash)
	err := os.Remove(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}
