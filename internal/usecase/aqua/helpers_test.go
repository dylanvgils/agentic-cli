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
	"github.com/dylanvgils/agentic-cli/internal/infra/redact"
	"github.com/dylanvgils/agentic-cli/internal/infra/secretstore"
	"github.com/stretchr/testify/require"
)

// fakeDocker implements Docker; a nil field succeeds with a zero value. tokens records each aqua call's token.
type fakeDocker struct {
	tokens         []redact.String
	buildAquaImage func(opts tools.BuildOptions) error
	aquaUpdate     func(config string) (string, string, error)
	aquaList       func(config string) (string, error)
	aquaDescribe   func(config string, packages []string) (string, error)
}

func (f *fakeDocker) BuildAquaImage(opts tools.BuildOptions) error {
	if f.buildAquaImage == nil {
		return nil
	}
	return f.buildAquaImage(opts)
}

func (f *fakeDocker) AquaUpdate(token redact.String, config string) (string, string, error) {
	f.tokens = append(f.tokens, token)
	if f.aquaUpdate == nil {
		return "", "", nil
	}
	return f.aquaUpdate(config)
}

func (f *fakeDocker) AquaList(token redact.String, config string) (string, error) {
	f.tokens = append(f.tokens, token)
	if f.aquaList == nil {
		return "", nil
	}
	return f.aquaList(config)
}

func (f *fakeDocker) AquaDescribe(token redact.String, config string, packages []string) (string, error) {
	f.tokens = append(f.tokens, token)
	if f.aquaDescribe == nil {
		return "", nil
	}
	return f.aquaDescribe(config, packages)
}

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

// aquaReturns fakes AquaUpdate with updated and log, recording each config.
func aquaReturns(configs *[]string, updated []string, log string) func(string) (string, string, error) {
	return func(config string) (string, string, error) {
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
