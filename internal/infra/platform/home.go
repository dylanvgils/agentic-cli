package platform

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ExpandHome replaces a leading ~, $HOME or ${HOME} with the user's home directory.
func ExpandHome(path string) (string, error) {
	rest, ok := cutHomePrefix(path)
	if !ok {
		return path, nil
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("expand home in %q: %w", path, err)
	}
	return home + rest, nil
}

// cutHomePrefix strips a leading ~, $HOME or ${HOME} that is a whole path element.
func cutHomePrefix(path string) (string, bool) {
	for _, prefix := range []string{"~", "${HOME}", "$HOME"} {
		rest, ok := strings.CutPrefix(path, prefix)
		if ok && (rest == "" || rest[0] == '/' || rest[0] == filepath.Separator) {
			return rest, true
		}
	}
	return "", false
}
