package agentichome

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/infra/hostfs"
)

// CustomToolsDirName is the $AGENTIC_HOME subdirectory holding the custom tools.
const CustomToolsDirName = "custom-tools"

// customToolExt ends every stored tool's file name.
const customToolExt = ".json"

// CustomToolHash returns the content hash of t.
func CustomToolHash(t agenticrc.Tool) string {
	// A Tool is plain data and always marshals
	data, _ := json.Marshal(t)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// SaveCustomTool stores t by name, replacing an earlier definition.
func SaveCustomTool(toolHome string, t agenticrc.Tool) error {
	if err := t.Validate(); err != nil {
		return err
	}
	path := customToolPath(toolHome, t.Name)
	return hostfs.Data.SaveJSON(path, t)
}

// RecordToolBuilt resets name's update check and stores defined, a project tool's definition, so any directory knows the
// tool; nil for any other tool.
func RecordToolBuilt(toolHome, name string, defined *agenticrc.Tool) error {
	var saveErr error
	if defined != nil {
		saveErr = SaveCustomTool(toolHome, *defined)
	}

	state, err := LoadState(toolHome)
	if err == nil {
		err = state.MarkToolChecked(name, time.Now(), toolHome)
	}
	return errors.Join(saveErr, err)
}

// LoadCustomTools returns the stored tools sorted by name; the error names the broken files it skipped.
func LoadCustomTools(toolHome string) ([]agenticrc.Tool, error) {
	names, err := customToolNames(toolHome)
	if err != nil {
		return nil, err
	}

	var loaded []agenticrc.Tool
	var errs []error
	for _, name := range names {
		t, err := loadCustomTool(toolHome, name)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		loaded = append(loaded, t)
	}
	return loaded, errors.Join(errs...)
}

// CustomToolChanged reports whether t differs from its stored definition, or has none.
func CustomToolChanged(toolHome string, t agenticrc.Tool) bool {
	stored, err := loadCustomTool(toolHome, t.Name)
	return err != nil || CustomToolHash(stored) != CustomToolHash(t)
}

// RemoveCustomTool deletes name's stored tool; a missing file or invalid name is a no-op.
func RemoveCustomTool(toolHome, name string) error {
	if agenticrc.CheckToolName(name) != nil {
		return nil
	}

	path := customToolPath(toolHome, name)
	err := os.Remove(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// customToolNames returns the sorted names of the stored tools.
func customToolNames(toolHome string) ([]string, error) {
	dir := filepath.Join(toolHome, CustomToolsDirName)
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	var names []string
	for _, entry := range entries {
		name, isTool := strings.CutSuffix(entry.Name(), customToolExt)
		if isTool && !entry.IsDir() {
			names = append(names, name)
		}
	}
	return names, nil
}

// loadCustomTool reads and validates name's stored tool; errors name its file.
func loadCustomTool(toolHome, name string) (agenticrc.Tool, error) {
	path := customToolPath(toolHome, name)
	t, err := hostfs.LoadJSON[agenticrc.Tool](path)
	if err != nil {
		return agenticrc.Tool{}, err
	}
	if t.Name != name {
		return agenticrc.Tool{}, fmt.Errorf("%s: defines tool %q, not %q", path, t.Name, name)
	}
	if err := t.Validate(); err != nil {
		return agenticrc.Tool{}, fmt.Errorf("%s: %w", path, err)
	}
	return t, nil
}

func customToolPath(toolHome, name string) string {
	return filepath.Join(toolHome, CustomToolsDirName, name+customToolExt)
}
