package urlmatch

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNormalizeHost(t *testing.T) {
	for _, tc := range []struct {
		name string
		host string
		want string
	}{
		{
			name: "lower-cases",
			host: "API.Example.Test",
			want: "api.example.test",
		},
		{
			name: "drops a trailing root dot",
			host: "api.example.test.",
			want: "api.example.test",
		},
		{
			name: "keeps a wildcard",
			host: "*.example.test",
			want: "*.example.test",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			got := NormalizeHost(tc.host)

			// Assert
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestNormalizeHosts(t *testing.T) {
	for _, tc := range []struct {
		name  string
		hosts []string
		want  []string
	}{
		{
			name: "none",
		},
		{
			name: "normalizes and drops duplicates in first-seen order",
			hosts: []string{
				"B.example.test",
				"a.example.test.",
				"b.example.test",
			},
			want: []string{
				"b.example.test",
				"a.example.test",
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			got := NormalizeHosts(tc.hosts)

			// Assert
			assert.Equal(t, tc.want, got)
		})
	}
}
