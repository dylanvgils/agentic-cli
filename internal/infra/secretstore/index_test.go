package secretstore

import (
	"os"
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

func TestStore_loadIndex(t *testing.T) {
	t.Run("returns an empty index when there is none", func(t *testing.T) {
		// Arrange
		store, _ := newTestStore(t)

		// Act
		idx, err := store.loadIndex()

		// Assert
		require.NoError(t, err)
		assert.Empty(t, idx)
	})

	t.Run("refuses a corrupt index", func(t *testing.T) {
		// Arrange
		store, _ := newTestStore(t)
		require.NoError(t, os.MkdirAll(store.dir, 0o700))
		require.NoError(t, os.WriteFile(store.indexPath(), []byte("{"), 0o600))

		// Act
		_, err := store.loadIndex()

		// Assert
		require.ErrorContains(t, err, "parse secret index")
	})
}
