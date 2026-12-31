package agenticrc

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
)

const rcFilename = ".agenticrc.toml"

// level is a dir with its .agenticrc.toml and tools dir paths, each empty if missing.
type level struct {
	dir   string
	rc    string
	tools string
}

// RCPath returns the path of dir's .agenticrc.toml.
func RCPath(dir string) string {
	return filepath.Join(dir, rcFilename)
}

// ToolsPath returns the path of dir's tools dir.
func ToolsPath(dir string) string {
	return filepath.Join(dir, toolsDir)
}

// LevelDir returns the dir that the .agenticrc.toml or tools dir at path belongs to.
func LevelDir(path string) string {
	parent := filepath.Dir(path)
	if strings.HasSuffix(path, toolsDir) {
		return filepath.Dir(parent)
	}
	return parent
}

// findLayers returns the layers Load merges and the dirs without one, both outermost first.
func findLayers(startDir string) ([]Layer, []string, error) {
	var layers []Layer
	var bareDirs []string

	for _, lvl := range collectLevels(startDir) {
		layer, err := loadLevel(lvl)
		if err != nil {
			return nil, nil, err
		}

		isBare := lvl.rc == "" && len(layer.Config.Tools) == 0
		if isBare {
			bareDirs = append(bareDirs, lvl.dir)
			continue
		}

		layers = append(layers, layer)
		if layer.Config.Root {
			break
		}
	}

	slices.Reverse(layers)
	slices.Reverse(bareDirs)
	return layers, bareDirs, nil
}

// collectLevels returns the levels from startDir up, innermost first.
func collectLevels(startDir string) []level {
	var levels []level
	dir := startDir

	for {
		lvl := level{
			dir:   dir,
			rc:    existingPath(RCPath(dir), false),
			tools: existingPath(ToolsPath(dir), true),
		}
		levels = append(levels, lvl)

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
