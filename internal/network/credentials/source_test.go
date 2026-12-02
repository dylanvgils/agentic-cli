package credentials

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/infra/secretstore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_resolver_parseSource(t *testing.T) {
	home := stubHome(t)

	t.Run("absolute path is a file source", func(t *testing.T) {
		// Act
		source, err := resolver{}.parseSource("/secrets/../example/token")

		// Assert
		require.NoError(t, err)
		assert.Equal(t, filepath.Clean("/example/token"), source.String())
	})

	t.Run("home prefixes are expanded", func(t *testing.T) {
		for _, spec := range []string{"~/.example/token", "$HOME/.example/token", "${HOME}/.example/token"} {
			// Act
			source, err := resolver{}.parseSource(spec)

			// Assert
			require.NoError(t, err, spec)
			assert.Equal(t, filepath.Join(home, ".example", "token"), source.String(), spec)
		}
	})

	t.Run("store prefix is a store source", func(t *testing.T) {
		// Act
		source, err := resolver{secrets: fakeStore{}}.parseSource("store:github")

		// Assert
		require.NoError(t, err)
		assert.Equal(t, "store:github", source.String())
	})

	for _, tc := range []struct {
		name    string
		spec    string
		wantErr string
	}{
		{name: "invalid store name is rejected", spec: "store:GitHub", wantErr: `invalid secret name "GitHub"`},
		{name: "tilde inside a name is not expanded", spec: "~other/token", wantErr: "must be absolute"},
		{name: "relative path is rejected", spec: "example/token", wantErr: "must be absolute"},
		{name: "scheme is unsupported", spec: "keychain:example-item", wantErr: `unsupported secret source "keychain:"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			_, err := resolver{}.parseSource(tc.spec)

			// Assert
			assert.ErrorContains(t, err, tc.wantErr)
		})
	}
}

func Test_fileSource_Resolve(t *testing.T) {
	t.Run("reads the file", func(t *testing.T) {
		// Arrange
		source := fileSource{path: writeSecret(t, "test-secret\n")}

		// Act
		data, notice, err := source.Resolve()

		// Assert
		require.NoError(t, err)
		assert.Equal(t, "test-secret\n", string(data))
		assert.Empty(t, notice)
	})

	for _, tc := range []struct {
		name    string
		path    func(t *testing.T) string
		wantErr string
	}{
		{
			name:    "missing file is an error",
			path:    func(t *testing.T) string { return filepath.Join(t.TempDir(), "missing") },
			wantErr: "read secret",
		},
		{
			name:    "directory is rejected",
			path:    func(t *testing.T) string { return t.TempDir() },
			wantErr: "not a regular file",
		},
		{
			name:    "oversized file is rejected",
			path:    func(t *testing.T) string { return writeSecret(t, strings.Repeat("a", secretstore.MaxValueSize+1)) },
			wantErr: "larger than",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			source := fileSource{path: tc.path(t)}

			// Act
			_, _, err := source.Resolve()

			// Assert
			assert.ErrorContains(t, err, tc.wantErr)
		})
	}
}

func Test_storeSource_Resolve(t *testing.T) {
	t.Run("returns the stored value", func(t *testing.T) {
		// Arrange
		source := storeSource{name: "github", secrets: fakeStore{"github": "test-secret"}}

		// Act
		data, notice, err := source.Resolve()

		// Assert
		require.NoError(t, err)
		assert.Equal(t, "test-secret", string(data))
		assert.Empty(t, notice)
	})

	t.Run("returns a notice when the secret has expired", func(t *testing.T) {
		// Arrange
		store := fakeStore{"github": "test-secret", expiredKey: "github"}
		source := storeSource{name: "github", secrets: store}

		// Act
		_, notice, err := source.Resolve()

		// Assert
		require.NoError(t, err)
		assert.Equal(t, "secret github expired on 2020-01-01; replace it with: agentic secret set github", notice)
	})

	t.Run("passes a store error on", func(t *testing.T) {
		// Arrange
		source := storeSource{name: "github", secrets: fakeStore{}}

		// Act
		_, _, err := source.Resolve()

		// Assert
		require.EqualError(t, err, "secret not found: github")
	})
}
