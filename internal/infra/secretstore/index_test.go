package secretstore

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_index_put(t *testing.T) {
	for _, tc := range []struct {
		name  string
		idx   index
		entry Entry
		want  index
	}{
		{
			name:  "adds an entry sorted by name",
			idx:   index{{Name: "zeta"}},
			entry: Entry{Name: "alpha"},
			want:  index{{Name: "alpha"}, {Name: "zeta"}},
		},
		{
			name: "replaces an entry of the same name",
			idx: index{
				{Name: "github", Backend: BackendKeychain},
				{Name: "zeta"},
			},
			entry: Entry{Name: "github", Backend: BackendFile},
			want: index{
				{Name: "github", Backend: BackendFile},
				{Name: "zeta"},
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			got := tc.idx.put(tc.entry)

			// Assert
			assert.Equal(t, tc.want, got)
		})
	}
}

func Test_index_without(t *testing.T) {
	// Arrange
	idx := index{
		{Name: "aqua"},
		{Name: "github"},
	}

	// Act
	got := idx.without("github")

	// Assert
	assert.Equal(t, index{{Name: "aqua"}}, got)
}

func Test_index_save(t *testing.T) {
	// Arrange
	dir := filepath.Join(t.TempDir(), storeDir)
	idx := index{{Name: "github", Backend: BackendKeychain}}

	// Act
	err := idx.save(dir)

	// Assert
	require.NoError(t, err)
	info, err := os.Stat(indexPath(dir))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	data, err := os.ReadFile(indexPath(dir))
	require.NoError(t, err)
	assert.JSONEq(t, `[{"name": "github", "backend": "keychain", "updated": "0001-01-01T00:00:00Z"}]`, string(data))
}

func Test_loadIndex(t *testing.T) {
	for _, tc := range []struct {
		name    string
		data    string
		want    index
		wantErr string
	}{
		{
			name: "returns an empty index when there is none",
		},
		{
			name: "reads the entries",
			data: `[{"name": "github", "backend": "file", "updated": "0001-01-01T00:00:00Z"}]`,
			want: index{{Name: "github", Backend: BackendFile}},
		},
		{
			name:    "refuses a corrupt index and points to prune",
			data:    "{",
			wantErr: "unexpected end of JSON input; run agentic secret prune to clear the store",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			dir := t.TempDir()
			if tc.data != "" {
				require.NoError(t, os.WriteFile(indexPath(dir), []byte(tc.data), 0o600))
			}

			// Act
			got, err := loadIndex(dir)

			// Assert
			if tc.wantErr != "" {
				require.ErrorContains(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func Test_salvageIndex(t *testing.T) {
	for _, tc := range []struct {
		name string
		data string
		want index
	}{
		{
			name: "valid JSON",
			data: `[{"name": "github", "backend": "keychain"}, {"name": "aqua", "backend": "file"}]`,
			want: index{{Name: "aqua"}, {Name: "github"}},
		},
		{
			name: "truncated JSON",
			data: `[{"name":"github","backend":"keychain"},{"name":"aq`,
			want: index{{Name: "github"}},
		},
		{
			name: "skips invalid names",
			data: `[{"name": "../outside"}, {"name": "GitHub"}]`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			idx := salvageIndex([]byte(tc.data))

			// Assert
			assert.Equal(t, tc.want, idx)
		})
	}
}
