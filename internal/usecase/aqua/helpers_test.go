package aqua

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/infra/secretstore"
	"github.com/stretchr/testify/require"
)

// fakeSecrets is an in-memory Secrets of name to value, each expiring on expires; err fails every Get.
type fakeSecrets struct {
	values  map[string]string
	expires time.Time
	err     error
}

func (f fakeSecrets) Get(name string) ([]byte, secretstore.Entry, error) {
	if f.err != nil {
		return nil, secretstore.Entry{}, f.err
	}
	value, ok := f.values[name]
	if !ok {
		return nil, secretstore.Entry{}, secretstore.ErrNotFound
	}
	entry := secretstore.Entry{
		Name:    name,
		Expires: f.expires,
	}
	return []byte(value), entry, nil
}

// writeRC writes content as dir's .agenticrc.toml and returns its path.
func writeRC(t *testing.T, dir, content string) string {
	t.Helper()
	path := filepath.Join(dir, ".agenticrc.toml")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	return path
}

// readFile returns path's content.
func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(data)
}

// aquaReturns fakes the update script's output with updated and log, recording each config.
func aquaReturns(configs *[]string, updated []string, log string) func(string) (string, error) {
	return func(config string) (string, error) {
		*configs = append(*configs, config)
		return tools.AquaConfig(updated) + tools.AquaLogMarker + "\n" + log, nil
	}
}

// rcLayer returns a layer at path pinning packages.
func rcLayer(path string, packages ...string) agenticrc.Layer {
	return agenticrc.Layer{
		Path:   path,
		Config: &agenticrc.Config{Build: agenticrc.Build{AquaPackages: packages}},
	}
}

// manyPackages returns `aqua list` output with n example packages.
func manyPackages(n int) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, "standard,example/tool%d\n", i)
	}
	return b.String()
}
