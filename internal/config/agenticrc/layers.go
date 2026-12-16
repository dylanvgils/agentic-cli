package agenticrc

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/BurntSushi/toml"
)

const rcFilename = ".agenticrc.toml"

// level is one dir's .agenticrc.toml and tools dir paths, each empty if missing.
type level struct {
	rc    string
	tools string
}

// findLayers returns the layers Load merges, outermost first.
func findLayers(startDir string) ([]Layer, error) {
	var layers []Layer

	for _, lvl := range collectLevels(startDir) {
		layer, err := loadLevel(lvl)
		if err != nil {
			return nil, err
		}

		onlyEmptyToolsDir := lvl.rc == "" && len(layer.Config.Tools) == 0
		if onlyEmptyToolsDir {
			continue
		}

		layers = append(layers, layer)
		if layer.Config.Root {
			break
		}
	}

	slices.Reverse(layers)
	return layers, nil
}

// collectLevels returns the levels from startDir up, innermost first.
func collectLevels(startDir string) []level {
	var levels []level
	dir := startDir

	for {
		lvl := level{
			rc:    existingPath(filepath.Join(dir, rcFilename), false),
			tools: existingPath(filepath.Join(dir, toolsDir), true),
		}
		if lvl.rc != "" || lvl.tools != "" {
			levels = append(levels, lvl)
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}

	return levels
}

// existingPath returns path when it exists as a dir (wantDir) or a non-dir, else "".
func existingPath(path string, wantDir bool) string {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() != wantDir {
		return ""
	}
	return path
}

// loadLevel parses lvl into one layer.
func loadLevel(lvl level) (Layer, error) {
	rc, err := loadRC(lvl.rc)
	if err != nil {
		return Layer{}, err
	}
	rc.Tools, err = loadToolFiles(lvl.tools)
	if err != nil {
		return Layer{}, err
	}
	return Layer{
		Path:   cmp.Or(lvl.rc, lvl.tools),
		Config: rc,
	}, nil
}

// loadRC parses the .agenticrc.toml at path, if any.
func loadRC(path string) (*Config, error) {
	if path == "" {
		return &Config{}, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return Parse(path, data)
}

// decodeStrict decodes TOML data into v, refusing unknown keys.
func decodeStrict(data []byte, v any) error {
	md, err := toml.Decode(string(data), v)
	if err != nil {
		return err
	}
	if keys := md.Undecoded(); len(keys) > 0 {
		return fmt.Errorf("unknown keys: %v", keys)
	}
	return nil
}
