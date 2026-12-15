package agenticrc

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const (
	// toolFileExt ends every tool file name.
	toolFileExt = ".toml"

	// toolFilePattern matches tool files, but no hidden ones.
	toolFilePattern = "[^.]*" + toolFileExt
)

// toolsDir holds a level's tool files, relative to the level's dir.
var toolsDir = filepath.Join(".agentic", "tools")

// loadToolFiles returns the tools defined in dir, sorted by name; none without a dir. Other entries are skipped, as
// $AGENTIC_HOME/tools is found here too and holds each tool's state.
func loadToolFiles(dir string) ([]Tool, error) {
	if dir == "" {
		return nil, nil
	}

	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", dir, err)
	}
	defer func() { _ = root.Close() }()

	rootFS := root.FS()
	files, err := fs.Glob(rootFS, toolFilePattern)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", dir, err)
	}

	tools := make([]Tool, len(files))
	for i, file := range files {
		if tools[i], err = loadToolFile(root, file); err != nil {
			path := filepath.Join(dir, file)
			return nil, fmt.Errorf("%s: %w", path, err)
		}
	}
	return tools, nil
}

// loadToolFile decodes and validates root's file, naming the tool after it.
func loadToolFile(root *os.Root, file string) (Tool, error) {
	// Follows symlinks only inside root
	data, err := root.ReadFile(file)
	if err != nil {
		return Tool{}, err
	}

	var tool Tool
	if err := decodeStrict(data, &tool); err != nil {
		return Tool{}, err
	}
	if tool.Name != "" {
		return Tool{}, errors.New("name is the file name: remove the name key")
	}

	tool.Name = strings.TrimSuffix(file, toolFileExt)
	return tool, tool.Validate()
}
