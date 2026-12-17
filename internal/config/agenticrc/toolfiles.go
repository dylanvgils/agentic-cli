package agenticrc

import (
	"encoding/json"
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

	// toolFilePattern matches tool files, except hidden ones.
	toolFilePattern = "[^.]*" + toolFileExt
)

// toolsDir holds a level's tool files, relative to the level's dir.
var toolsDir = filepath.Join(".agentic", "tools")

// loadToolFiles returns the tools defined in dir, sorted by name.
func loadToolFiles(dir string) ([]Tool, error) {
	if dir == "" {
		return nil, nil
	}

	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", dir, err)
	}
	defer func() { _ = root.Close() }()

	// Skips other entries: dir can be $AGENTIC_HOME/tools, full of state dirs
	rootFS := root.FS()
	files, err := fs.Glob(rootFS, toolFilePattern)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", dir, err)
	}

	tools := make([]Tool, len(files))
	for i, file := range files {
		name := strings.TrimSuffix(file, toolFileExt)
		// Before the errors below print the name unquoted
		if err := CheckToolName(name); err != nil {
			return nil, fmt.Errorf("%s: %w", dir, err)
		}
		if tools[i], err = loadToolFile(root, name); err != nil {
			path := filepath.Join(dir, file)
			return nil, fmt.Errorf("%s: %w", path, err)
		}
	}
	return tools, nil
}

// loadToolFile decodes and validates the tool file for name in root.
func loadToolFile(root *os.Root, name string) (Tool, error) {
	// Follows symlinks only inside root
	data, err := root.ReadFile(name + toolFileExt)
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

	tool.Name = name
	if tool, err = dropEmpty(tool); err != nil {
		return Tool{}, err
	}
	return tool, tool.Validate()
}

// dropEmpty returns t with its empty lists and maps nil, as its JSON leaves them out; `[]` then hashes like no key.
func dropEmpty(t Tool) (Tool, error) {
	data, err := json.Marshal(t)
	if err != nil {
		return Tool{}, err
	}

	var dropped Tool
	err = json.Unmarshal(data, &dropped)
	return dropped, err
}
