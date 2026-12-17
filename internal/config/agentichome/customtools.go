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

// CustomToolsDirName is the $AGENTIC_HOME subdirectory holding the custom tools by content hash.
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

// SaveCustomTool stores t by CustomToolHash.
func SaveCustomTool(toolHome string, t agenticrc.Tool) error {
	if err := t.Validate(); err != nil {
		return err
	}
	hash := CustomToolHash(t)
	path := customToolPath(toolHome, hash)
	return hostfs.Data.SaveJSON(path, t)
}

// RecordToolBuilt resets name's update check and stores defined, nil unless it's a project tool.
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

// LoadCustomTools returns the stored tools, several per name possible; the error names the broken files it skipped.
func LoadCustomTools(toolHome string) ([]agenticrc.Tool, error) {
	hashes, err := customToolHashes(toolHome)
	if err != nil {
		return nil, err
	}

	var loaded []agenticrc.Tool
	var errs []error
	for _, hash := range hashes {
		t, err := loadCustomTool(toolHome, hash)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		loaded = append(loaded, t)
	}
	return loaded, errors.Join(errs...)
}

// RecordedTool returns name's definition stored under hash, never another one.
func RecordedTool(toolHome, name, hash string) (agenticrc.Tool, error) {
	if validContentHash.MatchString(hash) {
		t, err := loadCustomTool(toolHome, hash)
		if err == nil && t.Name == name {
			return t, nil
		}
	}
	return agenticrc.Tool{}, fmt.Errorf(
		"no stored definition of %s for this image: run agentic build %s in the project that defines it", name, name)
}

// RemoveCustomTool deletes the tool stored under hash; a missing file or malformed hash is a no-op.
func RemoveCustomTool(toolHome, hash string) error {
	if !validContentHash.MatchString(hash) {
		return nil
	}

	path := customToolPath(toolHome, hash)
	err := os.Remove(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// customToolHashes returns the sorted hashes of the stored tools, ignoring other files.
func customToolHashes(toolHome string) ([]string, error) {
	dir := filepath.Join(toolHome, CustomToolsDirName)
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	var hashes []string
	for _, entry := range entries {
		hash, isTool := strings.CutSuffix(entry.Name(), customToolExt)
		if isTool && !entry.IsDir() && validContentHash.MatchString(hash) {
			hashes = append(hashes, hash)
		}
	}
	return hashes, nil
}

// loadCustomTool reads the tool stored under hash, refusing other content; errors name its file.
func loadCustomTool(toolHome, hash string) (agenticrc.Tool, error) {
	path := customToolPath(toolHome, hash)
	t, err := hostfs.LoadJSON[agenticrc.Tool](path)
	if err != nil {
		return agenticrc.Tool{}, err
	}
	if CustomToolHash(t) != hash {
		return agenticrc.Tool{}, fmt.Errorf("%s: content doesn't match its name", path)
	}
	if err := t.Validate(); err != nil {
		return agenticrc.Tool{}, fmt.Errorf("%s: %w", path, err)
	}
	return t, nil
}

func customToolPath(toolHome, hash string) string {
	return filepath.Join(toolHome, CustomToolsDirName, hash+customToolExt)
}
