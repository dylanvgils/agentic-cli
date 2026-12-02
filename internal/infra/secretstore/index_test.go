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
			idx:   index{Secrets: []Entry{{Name: "zeta"}}},
			entry: Entry{Name: "alpha"},
			want:  index{Secrets: []Entry{{Name: "alpha"}, {Name: "zeta"}}},
		},
		{
			name: "replaces an entry of the same name",
			idx: index{
				KeychainID: "test-id",
				Secrets: []Entry{
					{Name: "github", Backend: BackendKeychain},
					{Name: "zeta"},
				},
			},
			entry: Entry{Name: "github", Backend: BackendFile},
			want: index{
				KeychainID: "test-id",
				Secrets: []Entry{
					{Name: "github", Backend: BackendFile},
					{Name: "zeta"},
				},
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
		Secrets: []Entry{
			{Name: "aqua"},
			{Name: "github"},
		},
	}

	// Act
	got := idx.without("github")

	// Assert
	assert.Equal(t, index{Secrets: []Entry{{Name: "aqua"}}}, got)
}

func Test_index_service(t *testing.T) {
	for _, tc := range []struct {
		name    string
		idx     index
		want    string
		wantErr error
	}{
		{
			name: "ends with the keychain ID",
			idx:  index{KeychainID: "test-id"},
			want: "agentic:test-id",
		},
		{
			name:    "fails without a keychain ID",
			wantErr: errNoKeychainID,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			service, err := tc.idx.service()

			// Assert
			require.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, tc.want, service)
		})
	}
}

func Test_index_save(t *testing.T) {
	// Arrange
	dir := filepath.Join(t.TempDir(), storeDir)
	idx := index{
		KeychainID: "test-id",
		Secrets:    []Entry{{Name: "github", Backend: BackendKeychain}},
	}

	// Act
	err := idx.save(dir)

	// Assert
	require.NoError(t, err)
	info, err := os.Stat(indexPath(dir))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	data, err := os.ReadFile(indexPath(dir))
	require.NoError(t, err)
	assert.JSONEq(t, `{"keychain_id": "test-id", "secrets": [{"name": "github", "backend": "keychain", "updated": "0001-01-01T00:00:00Z"}]}`, string(data))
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
			name: "reads the keychain ID and entries",
			data: `{"keychain_id": "test-id", "secrets": [{"name": "github", "backend": "file"}]}`,
			want: index{
				KeychainID: "test-id",
				Secrets:    []Entry{{Name: "github", Backend: BackendFile}},
			},
		},
		{
			name: "reads a v0.67.0 list without a keychain ID",
			data: ` [{"name": "github", "backend": "file"}]`,
			want: index{Secrets: []Entry{{Name: "github", Backend: BackendFile}}},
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
