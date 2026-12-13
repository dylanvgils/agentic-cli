package agenticrc

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
)

// toolFileExt ends every tool file name.
const toolFileExt = ".toml"

// toolsDir holds a level's tool files, relative to the level's dir.
var toolsDir = filepath.Join(".agentic", "tools")

// loadToolFiles returns the tools defined in dir, one <name>.toml each, sorted by name; hidden files are skipped.
func loadToolFiles(dir string) ([]Tool, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", dir, err)
	}
	defer func() { _ = root.Close() }()

	rootFS := root.FS()
	entries, err := fs.ReadDir(rootFS, ".")
	if err != nil {
		return nil, fmt.Errorf("%s: %w", dir, err)
	}

	var tools []Tool
	for _, entry := range entries {
		file := entry.Name()
		if strings.HasPrefix(file, ".") {
			continue
		}
		tool, err := loadToolFile(root, file)
		if err != nil {
			path := filepath.Join(dir, file)
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		tools = append(tools, tool)
	}
	return tools, nil
}

// loadToolFile decodes and validates the tool file named file in root, naming the tool after the file.
func loadToolFile(root *os.Root, file string) (Tool, error) {
	name, isTOML := strings.CutSuffix(file, toolFileExt)
	if !isTOML {
		return Tool{}, fmt.Errorf("not a tool file: name it <tool>%s", toolFileExt)
	}

	// Follows symlinks only inside root
	data, err := root.ReadFile(file)
	if err != nil {
		return Tool{}, err
	}

	var tool Tool
	md, err := toml.Decode(string(data), &tool)
	if err != nil {
		return Tool{}, err
	}
	if keys := md.Undecoded(); len(keys) > 0 {
		return Tool{}, fmt.Errorf("unknown keys: %v", keys)
	}
	if tool.Name != "" {
		return Tool{}, errors.New("name is the file name: remove the name key")
	}

	tool.Name = name
	return tool, tool.Validate()
}
