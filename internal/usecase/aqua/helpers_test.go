package aqua

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/stretchr/testify/require"
)

// fakeDocker implements Docker; a nil field succeeds with a zero value.
type fakeDocker struct {
	buildAquaImage func(image string, opts tools.BuildOptions) error
	aquaUpdate     func(image, config string) (string, string, error)
	aquaList       func(image, config string) (string, error)
	aquaDescribe   func(image, config string, packages []string) (string, error)
}

func (f *fakeDocker) BuildAquaImage(image string, opts tools.BuildOptions) error {
	if f.buildAquaImage == nil {
		return nil
	}
	return f.buildAquaImage(image, opts)
}

func (f *fakeDocker) AquaUpdate(image, config string) (string, string, error) {
	if f.aquaUpdate == nil {
		return "", "", nil
	}
	return f.aquaUpdate(image, config)
}

func (f *fakeDocker) AquaList(image, config string) (string, error) {
	if f.aquaList == nil {
		return "", nil
	}
	return f.aquaList(image, config)
}

func (f *fakeDocker) AquaDescribe(image, config string, packages []string) (string, error) {
	if f.aquaDescribe == nil {
		return "", nil
	}
	return f.aquaDescribe(image, config, packages)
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

// aquaReturns fakes AquaUpdate with updated and log, recording each config.
func aquaReturns(configs *[]string, updated []string, log string) func(string, string) (string, string, error) {
	return func(_, config string) (string, string, error) {
		*configs = append(*configs, config)
		return tools.AquaConfig(updated), log, nil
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
