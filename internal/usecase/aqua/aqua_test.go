package aqua

import (
	"errors"
	"testing"
	"time"

	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams/iostreamstest"
	"github.com/dylanvgils/agentic-cli/internal/infra/redact"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker/dockertest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestService_startAqua(t *testing.T) {
	t.Run("builds the image on the registry's base and holds the token", func(t *testing.T) {
		// Arrange
		var opts tools.BuildOptions
		d := &dockertest.Fake{
			BuildAquaImageFn: func(o tools.BuildOptions) error {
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
		assert.Equal(t, redact.String("test-secret"), session.token)
	})

	t.Run("refuses when the image build fails", func(t *testing.T) {
		// Arrange
		d := &dockertest.Fake{
			BuildAquaImageFn: func(tools.BuildOptions) error { return errors.New("build failed") },
		}

		// Act
		_, err := New(d, fakeSecrets{}).startAqua("")

		// Assert
		require.EqualError(t, err, "build failed")
	})
}

func TestService_githubToken(t *testing.T) {
	for _, tc := range []struct {
		name       string
		env        string
		secrets    fakeSecrets
		want       redact.String
		wantErr    string
		wantStderr string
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
			name: "warns when the stored aqua secret has expired",
			secrets: fakeSecrets{
				values:  map[string]string{"aqua": "stored-secret"},
				expires: time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC),
			},
			want:       "stored-secret",
			wantStderr: "agentic: warning: secret aqua expired on 2020-01-01; replace it with: agentic secret set aqua\n",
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
			svc := New(&dockertest.Fake{}, tc.secrets)
			stderr := iostreamstest.StubErr(t)

			// Act
			token, err := svc.githubToken()

			// Assert
			if tc.wantErr != "" {
				require.EqualError(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, token)
			assert.Equal(t, tc.wantStderr, stderr.String())
		})
	}
}
