package sandbox

import (
	"bytes"
	"fmt"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCredential_String(t *testing.T) {
	// Arrange
	cred := Credential{
		Name:   "EXAMPLE_TOKEN",
		Hosts:  []string{"api.example.test", "git.example.test"},
		Secret: "test-secret",
	}

	// Act
	result := cred.String()

	// Assert
	assert.Equal(t, "EXAMPLE_TOKEN@api.example.test,git.example.test", result)
}

func TestCredential_EnvNames(t *testing.T) {
	for _, tc := range []struct {
		name string
		cred Credential
		want []string
	}{
		{
			name: "name and aliases",
			cred: Credential{
				Name:    "EXAMPLE_TOKEN",
				Aliases: []string{"EXAMPLE_KEY"},
			},
			want: []string{"EXAMPLE_TOKEN", "EXAMPLE_KEY"},
		},
		{
			name: "none for a registry login",
			cred: Credential{
				Name:     "AGENTIC_REGISTRY_1",
				Username: "robot$test",
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			names := tc.cred.EnvNames()

			// Assert
			assert.Equal(t, tc.want, names)
		})
	}
}

func TestCredential_redactsSecret(t *testing.T) {
	cred := Credential{
		Name:   "EXAMPLE_TOKEN",
		Hosts:  []string{"api.example.test"},
		Secret: "test-secret",
	}

	for _, tc := range []struct {
		name  string
		print func() string
	}{
		{
			name:  "plus v",
			print: func() string { return fmt.Sprintf("%+v", []Credential{cred}) },
		},
		{
			name:  "go syntax",
			print: func() string { return fmt.Sprintf("%#v", cred) },
		},
		{
			name: "slog attr",
			print: func() string {
				var buf bytes.Buffer
				slog.New(slog.NewTextHandler(&buf, nil)).Info("credential", "credential", cred)
				return buf.String()
			},
		},
		{
			name: "slog json attr",
			print: func() string {
				var buf bytes.Buffer
				slog.New(slog.NewJSONHandler(&buf, nil)).Info("credential", "credential", cred)
				return buf.String()
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			out := tc.print()

			// Assert
			assert.NotContains(t, out, "test-secret")
			assert.Contains(t, out, "api.example.test")
		})
	}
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
