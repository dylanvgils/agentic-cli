package aqua

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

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
