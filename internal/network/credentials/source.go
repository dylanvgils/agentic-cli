package credentials

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/dylanvgils/agentic-cli/internal/infra/secretstore"
)

// sourceScheme matches a "scheme:" prefix of two or more characters, so Windows drive letters are not schemes.
var sourceScheme = regexp.MustCompile(`^([a-zA-Z][a-zA-Z0-9+.-]+):`)

// Store is the secret store that store:<name> sources read from.
type Store interface {
	Get(name string) ([]byte, secretstore.Entry, error)
}

// SecretSource yields a secret's raw value.
type SecretSource interface {
	// Resolve returns the raw value and a notice to show the user, e.g. that it expires soon; empty when there is none
	Resolve() ([]byte, string, error)
	// String describes the source for display; it never contains the secret
	String() string
}

// fileSource reads the secret from a regular file on the host.
type fileSource struct {
	path string
}

// Resolve reads the file, refusing anything but a regular file of at most secretstore.MaxValueSize bytes.
func (s fileSource) Resolve() ([]byte, string, error) {
	// Check before opening: opening a FIFO blocks until a writer appears
	info, err := os.Stat(s.path)
	if err != nil {
		return nil, "", fmt.Errorf("read secret: %w", err)
	}
	if err := checkRegular(info); err != nil {
		return nil, "", fmt.Errorf("read secret %s: %w", s.path, err)
	}

	file, err := os.Open(s.path)
	if err != nil {
		return nil, "", fmt.Errorf("read secret: %w", err)
	}
	defer func() { _ = file.Close() }()

	// Check again in case the path was swapped after the first check
	info, err = file.Stat()
	if err != nil {
		return nil, "", fmt.Errorf("read secret %s: %w", s.path, err)
	}
	if err := checkRegular(info); err != nil {
		return nil, "", fmt.Errorf("read secret %s: %w", s.path, err)
	}

	data, err := readLimited(file)
	if err != nil {
		return nil, "", fmt.Errorf("read secret %s: %w", s.path, err)
	}
	return data, "", nil
}

// String returns the file path.
func (s fileSource) String() string {
	return s.path
}

// storeSource reads a secret from the secret store.
type storeSource struct {
	name    string
	secrets Store
}

// Resolve returns the stored value, with a notice when it has expired or expires soon.
func (s storeSource) Resolve() ([]byte, string, error) {
	value, entry, err := s.secrets.Get(s.name)
	if err != nil {
		return nil, "", err
	}
	return value, entry.ExpiryNotice(time.Now()), nil
}

// String returns the store reference.
func (s storeSource) String() string {
	return storeScheme + s.name
}

// parseSource returns spec's source: store:<name>, else an absolute path that may start with ~ or $HOME.
func (res resolver) parseSource(spec string) (SecretSource, error) {
	if name, ok := strings.CutPrefix(spec, storeScheme); ok {
		if err := secretstore.CheckName(name); err != nil {
			return nil, err
		}
		return storeSource{name: name, secrets: res.secrets}, nil
	}

	if match := sourceScheme.FindStringSubmatch(spec); match != nil {
		return nil, fmt.Errorf("unsupported secret source %q", match[1]+":")
	}

	path, err := expandHome(spec)
	if err != nil {
		return nil, err
	}
	if !filepath.IsAbs(path) {
		return nil, fmt.Errorf("secret path %q must be absolute or start with ~", spec)
	}
	return fileSource{path: filepath.Clean(path)}, nil
}

// expandHome replaces a leading ~, $HOME or ${HOME} with the user's home directory.
func expandHome(path string) (string, error) {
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

// cutHomePrefix strips a leading ~, $HOME or ${HOME} that is the whole path or followed by a separator.
func cutHomePrefix(path string) (string, bool) {
	for _, prefix := range []string{"~", "${HOME}", "$HOME"} {
		rest, ok := strings.CutPrefix(path, prefix)
		if ok && (rest == "" || rest[0] == '/' || rest[0] == filepath.Separator) {
			return rest, true
		}
	}
	return "", false
}

// checkRegular refuses directories, devices, pipes and other non-regular files.
func checkRegular(info os.FileInfo) error {
	if !info.Mode().IsRegular() {
		return fmt.Errorf("not a regular file")
	}
	return nil
}

// readLimited reads file, failing if it holds more than secretstore.MaxValueSize bytes.
func readLimited(file *os.File) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(file, secretstore.MaxValueSize+1))
	if err != nil {
		return nil, err
	}
	if len(data) > secretstore.MaxValueSize {
		return nil, fmt.Errorf("larger than %d bytes", secretstore.MaxValueSize)
	}
	return data, nil
}
