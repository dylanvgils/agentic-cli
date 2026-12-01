package microsandbox

import (
	"os"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_newPlaceholders(t *testing.T) {
	// Arrange
	creds := []sandbox.Credential{
		{Name: "EXAMPLE_TOKEN"},
		{Name: "GITHUB_TOKEN", Format: sandbox.PlaceholderGitHubPAT},
	}

	// Act
	placeholders, err := newPlaceholders(creds)

	// Assert
	require.NoError(t, err)
	assert.Regexp(t, `^agentic-`, placeholders["EXAMPLE_TOKEN"])
	assert.Regexp(t, `^github_pat_`, placeholders["GITHUB_TOKEN"])
}

func Test_writeSecretConf(t *testing.T) {
	// Arrange
	stubRunTempDir(t)
	creds := []sandbox.Credential{
		{
			Name:    "GITHUB_TOKEN",
			Hosts:   []string{"acme.ghe.com", "API.acme.ghe.com."},
			Headers: []string{"Authorization"},
			Secret:  "test-secret",
		},
		{
			Name:    "OTHER_KEY",
			Hosts:   []string{"api.other.test"},
			Headers: []string{"X-Api-Key"},
			Secret:  "other-secret",
		},
	}
	placeholders := map[string]string{"GITHUB_TOKEN": "github_pat_example", "OTHER_KEY": "other_example"}

	// Act
	path, err := writeSecretConf(testRunID, creds, placeholders)

	// Assert
	require.NoError(t, err)
	assert.Equal(t, secretConfPath(testRunID), path)
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, `"GITHUB_TOKEN":
  value: "${GITHUB_TOKEN}"
  placeholder: "github_pat_example"
  allow:
    - "acme.ghe.com"
    - "api.acme.ghe.com"
  substitution:
    headers: true
    header_fields:
      - "authorization"
"OTHER_KEY":
  value: "${OTHER_KEY}"
  placeholder: "other_example"
  allow:
    - "api.other.test"
  substitution:
    headers: true
    header_fields:
      - "x-api-key"
`, string(data))
}
