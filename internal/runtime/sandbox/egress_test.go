package sandbox

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestEgressMode_Enabled(t *testing.T) {
	for _, tc := range []struct {
		name string
		mode EgressMode
		want bool
	}{
		{name: "zero value is off", mode: EgressMode(0)},
		{name: "off is disabled", mode: EgressOff},
		{name: "enforce is enabled", mode: EgressEnforce, want: true},
		{name: "monitor is enabled", mode: EgressMonitor, want: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			result := tc.mode.Enabled()

			// Assert
			assert.Equal(t, tc.want, result)
		})
	}
}

func TestProxyCA_String(t *testing.T) {
	ca := ProxyCA{
		CertPEM: []byte("test-ca-cert"),
		KeyPEM:  []byte("test-ca-key"),
	}

	for _, format := range []string{"%v", "%s", "%+v", "%#v"} {
		t.Run(format, func(t *testing.T) {
			// Act
			out := fmt.Sprintf(format, ca)

			// Assert
			assert.Contains(t, out, "test-ca-cert")
			assert.Contains(t, out, "[redacted]")
			assert.NotContains(t, out, "test-ca-key")
		})
	}
}

func Test_redactedKey(t *testing.T) {
	for _, tc := range []struct {
		name string
		key  []byte
		want string
	}{
		{name: "set key is redacted", key: []byte("test-ca-key"), want: "[redacted]"},
		{name: "empty key shows nothing", key: nil, want: ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			result := redactedKey(tc.key)

			// Assert
			assert.Equal(t, tc.want, result)
		})
	}
}

func TestEgressPolicy_HasPathRules(t *testing.T) {
	for _, tc := range []struct {
		name  string
		rules []AllowRule
		want  bool
	}{
		{name: "whole-host rules have none", rules: []AllowRule{{Host: "api.example.test"}}},
		{
			name:  "a rule with paths counts",
			rules: []AllowRule{{Host: "api.example.test"}, {Host: "raw.example.test", Paths: []string{"/a"}}},
			want:  true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			result := EgressPolicy{Rules: tc.rules}.HasPathRules()

			// Assert
			assert.Equal(t, tc.want, result)
		})
	}
}

func TestDecryptedHosts(t *testing.T) {
	creds := []Credential{{Hosts: []string{"API.example.test."}}}
	rules := []AllowRule{
		{Host: "whole.example.test"},
		{
			Host:  "api.example.test",
			Paths: []string{"/v1/**"},
		},
		{
			Host:  "raw.example.test",
			Paths: []string{"/org/**"},
		},
	}

	for _, tc := range []struct {
		name  string
		creds []Credential
		rules []AllowRule
		want  []string
	}{
		{
			name: "none",
		},
		{
			name:  "whole-host rules aren't decrypted",
			rules: []AllowRule{{Host: "whole.example.test"}},
		},
		{
			name:  "credential and path rule hosts, normalized, without duplicates",
			creds: creds,
			rules: rules,
			want: []string{
				"api.example.test",
				"raw.example.test",
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			hosts := DecryptedHosts(tc.creds, tc.rules)

			// Assert
			assert.Equal(t, tc.want, hosts)
		})
	}
}

func TestAllowWhole(t *testing.T) {
	// Arrange
	rules := []AllowRule{{Host: "api.example.test"}, {Host: "raw.example.test", Paths: []string{"/a"}}}

	// Act
	whole := AllowWhole(rules)

	// Assert
	assert.Equal(t, []AllowRule{{Host: "api.example.test"}, {Host: "raw.example.test"}}, whole)
	assert.Equal(t, []string{"/a"}, rules[1].Paths, "the input is left as is")
}

func TestEgressPolicy_WholeHosts(t *testing.T) {
	// Arrange
	policy := EgressPolicy{
		Rules: []AllowRule{
			{Host: "api.example.test"},
			{Host: "raw.example.test", Paths: []string{"/a"}},
			{Host: ".example.org"},
		},
	}

	// Act
	hosts := policy.WholeHosts()

	// Assert
	assert.Equal(t, []string{"api.example.test", ".example.org"}, hosts)
}
