package sandbox

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/dylanvgils/agentic-cli/internal/infra/hostfs"
)

// runTempDirPrefix starts every run temp dir's name.
const runTempDirPrefix = "agentic-run-"

// RunTempDir returns run id's private dir in the OS temp dir, holding the host files a run must not leave behind.
func RunTempDir(id RunID) string {
	return filepath.Join(os.TempDir(), runTempDirPrefix+id.String())
}

// CreateRunTempDir creates run id's temp dir, failing if it exists, so nobody else can have prepared it.
func CreateRunTempDir(id RunID) error {
	if err := id.Validate(); err != nil {
		return err
	}
	dir := RunTempDir(id)
	if err := hostfs.Private.Mkdir(dir); err != nil {
		return fmt.Errorf("create run temp dir: %w", err)
	}
	return nil
}

// CreateRunFile creates name in run id's temp dir, readable only by this user and failing if it exists.
func CreateRunFile(id RunID, name string) (*os.File, error) {
	path := filepath.Join(RunTempDir(id), name)
	return os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, hostfs.Private.File())
}

// WriteRunFile writes content to a new CreateRunFile file, removing it on failure.
func WriteRunFile(id RunID, name, content string) (string, error) {
	f, err := CreateRunFile(id, name)
	if err != nil {
		return "", err
	}

	_, err = f.WriteString(content)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

// RemoveRunTempDir removes run id's temp dir with its files; a missing one is fine.
func RemoveRunTempDir(id RunID) error {
	if err := id.Validate(); err != nil {
		return err
	}
	dir := RunTempDir(id)
	if err := os.RemoveAll(dir); err != nil {
		return fmt.Errorf("remove run temp dir: %w", err)
	}
	return nil
}
