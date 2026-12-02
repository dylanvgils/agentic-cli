package secretstore

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/dylanvgils/agentic-cli/internal/infra/hostfs"
)

// fileBackend keeps each secret in a private file in dir, for where no keychain works.
type fileBackend struct {
	dir string
}

// Set writes value to name's file.
func (f fileBackend) Set(name string, value []byte) error {
	if err := hostfs.Private.MkdirAll(f.dir); err != nil {
		return err
	}
	return hostfs.Private.ReplaceFile(f.path(name), value)
}

// Get returns name's value.
func (f fileBackend) Get(name string) ([]byte, error) {
	return os.ReadFile(f.path(name))
}

// Delete removes name's file; one that is already gone counts as removed.
func (f fileBackend) Delete(name string) error {
	err := os.Remove(f.path(name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// path returns name's file.
func (f fileBackend) path(name string) string {
	return filepath.Join(f.dir, name)
}
