package aqua

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/image/sidecars"
	"github.com/dylanvgils/agentic-cli/internal/image/toolimage"
	"github.com/dylanvgils/agentic-cli/internal/infra/redact"
	"github.com/stretchr/testify/require"
)

// fakeToken is a TokenSource returning its own value.
type fakeToken redact.String

func (f fakeToken) Value() redact.String {
	return redact.String(f)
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
		return toolimage.AquaConfig(updated) + sidecars.AquaLogMarker + "\n" + log, nil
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
