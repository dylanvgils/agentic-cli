package urlmatch

import (
	"strings"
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

func TestValidHost(t *testing.T) {
	cases := map[string]struct {
		host string
		want bool
	}{
		"hostname":            {"api.example.test", true},
		"inner hyphen":        {"api-v2.example.test", true},
		"ipv4":                {"127.0.0.1", true},
		"ipv6":                {"::1", true},
		"empty":               {"", false},
		"wildcard":            {"*.example.test", false},
		"leading dot":         {".example.test", false},
		"empty label":         {"api..example.test", false},
		"leading hyphen":      {"-api.example.test", false},
		"trailing hyphen":     {"api-.example.test", false},
		"underscore":          {"api_key.example.test", false},
		"port":                {"api.example.test:443", false},
		"label over 63 chars": {strings.Repeat("a", 64) + ".example.test", false},
		"name over max":       {strings.Repeat("a.", maxHostLen/2) + "test", false},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			// Act
			got := ValidHost(c.host)

			// Assert
			assert.Equal(t, c.want, got)
		})
	}
}

func TestValidHostEntry(t *testing.T) {
	for entry, want := range map[string]bool{
		"api.example.test":            true,
		"API.Example.Test.":           true,
		"::1":                         true,
		".example.test":               true,
		"*.example.test":              true,
		"*":                           false,
		"*.":                          false,
		"api.*.example.test":          false,
		"https://api.example.test/v1": false,
		"api.example.test:443":        false,
	} {
		t.Run(entry, func(t *testing.T) {
			// Act
			got := ValidHostEntry(entry)

			// Assert
			assert.Equal(t, want, got)
		})
	}
}
