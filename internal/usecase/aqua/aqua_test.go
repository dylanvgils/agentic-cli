package aqua

import (
	"errors"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestService_startAqua(t *testing.T) {
	t.Run("builds the image on the registry's base and holds the token", func(t *testing.T) {
		// Arrange
		var opts tools.BuildOptions
		d := &fakeDocker{
			buildAquaImage: func(_ string, o tools.BuildOptions) error {
				opts = o
				return nil
			},
		}
		t.Setenv("GITHUB_TOKEN", "test-secret")

		// Act
		session, err := New(d, fakeSecrets{}).startAqua("registry.example.test")

		// Assert
		require.NoError(t, err)
		assert.Equal(t, tools.BuildOptions{Registry: "registry.example.test"}, opts)
		assert.Equal(t, "test-secret", session.token)
	})

	t.Run("refuses when the image build fails", func(t *testing.T) {
		// Arrange
		d := &fakeDocker{
			buildAquaImage: func(string, tools.BuildOptions) error { return errors.New("build failed") },
		}

		// Act
		_, err := New(d, fakeSecrets{}).startAqua("")

		// Assert
		require.EqualError(t, err, "build failed")
	})
}

func TestService_githubToken(t *testing.T) {
	for _, tc := range []struct {
		name    string
		env     string
		secrets fakeSecrets
		want    string
		wantErr string
	}{
		{
			name:    "host GITHUB_TOKEN wins over the stored secret",
			env:     "env-secret",
			secrets: fakeSecrets{values: map[string]string{"aqua": "stored-secret"}},
			want:    "env-secret",
		},
		{
			name:    "uses the stored aqua secret without GITHUB_TOKEN",
			secrets: fakeSecrets{values: map[string]string{"aqua": "stored-secret"}},
			want:    "stored-secret",
		},
		{
			name: "no token without either",
		},
		{
			name:    "a store failure is an error",
			secrets: fakeSecrets{err: errors.New("keychain locked")},
			wantErr: "keychain locked",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			t.Setenv("GITHUB_TOKEN", tc.env)
			svc := New(&fakeDocker{}, tc.secrets)

			// Act
			token, err := svc.githubToken()

			// Assert
			if tc.wantErr != "" {
				require.EqualError(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, token)
		})
	}
}
