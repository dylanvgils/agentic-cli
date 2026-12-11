package migrations

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRenameMarketplaceIndex(t *testing.T) {
	// Arrange
	home := t.TempDir()
	dir := filepath.Join(home, "marketplaces")
	require.NoError(t, os.MkdirAll(dir, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".usage.json"), []byte(`{"marketplaces":{}}`), 0o640))

	// Act
	err := RenameMarketplaceIndex(home)

	// Assert
	require.NoError(t, err)
	assert.NoFileExists(t, filepath.Join(dir, ".usage.json"))
	assertJSONFile(t, filepath.Join(dir, "index.json"), `{"marketplaces":{}}`)
}
