package sandbox

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCredential_String(t *testing.T) {
	// Arrange
	cred := Credential{Name: "EXAMPLE_TOKEN", Hosts: []string{"api.example.test", "git.example.test"}, Secret: "test-secret"}

	// Act
	result := fmt.Sprintf("%v %+v", cred, []Credential{cred})

	// Assert
	assert.NotContains(t, result, "test-secret")
	assert.Contains(t, result, "EXAMPLE_TOKEN@api.example.test,git.example.test")
}

func TestNewPlaceholder(t *testing.T) {
	for _, tc := range []struct {
		name    string
		format  PlaceholderFormat
		pattern string
	}{
		{
			name:    "default is agentic-prefixed hex",
			format:  "",
			pattern: `^agentic-[0-9a-f]{24}$`,
		},
		{
			name:    "github-pat is a fine-grained PAT shape",
			format:  PlaceholderGitHubPAT,
			pattern: `^github_pat_[A-Za-z0-9]{22}_[A-Za-z0-9]{59}$`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			placeholder, err := NewPlaceholder(tc.format)

			// Assert
			require.NoError(t, err)
			assert.Regexp(t, tc.pattern, placeholder)
		})
	}
}
