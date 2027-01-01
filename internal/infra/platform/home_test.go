package platform

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExpandHome(t *testing.T) {
	home, err := os.UserHomeDir()
	require.NoError(t, err)

	for _, tc := range []struct {
		name string
		path string
		want string
	}{
		{
			name: "tilde",
			path: "~/example",
			want: home + "/example",
		},
		{
			name: "variable",
			path: "$HOME/example",
			want: home + "/example",
		},
		{
			name: "variable in braces",
			path: "${HOME}/example",
			want: home + "/example",
		},
		{
			name: "only the home dir",
			path: "~",
			want: home,
		},
		{
			name: "another user's home dir",
			path: "~user/example",
			want: "~user/example",
		},
		{
			name: "tilde further on",
			path: "/example/~/dir",
			want: "/example/~/dir",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			path, err := ExpandHome(tc.path)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tc.want, path)
		})
	}
}
