package sandbox

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDockerConfig(t *testing.T) {
	logins := []RegistryLogin{
		{
			Host:        "registry.example.test",
			Username:    "robot$test",
			Placeholder: "test-placeholder",
		},
		{
			Host:        "other.example.test",
			Username:    "other",
			Placeholder: "test-placeholder-2",
		},
	}

	const auths = `"auths": {
		"registry.example.test": {"auth": "cm9ib3QkdGVzdDp0ZXN0LXBsYWNlaG9sZGVy"},
		"other.example.test": {"auth": "b3RoZXI6dGVzdC1wbGFjZWhvbGRlci0y"}
	}`
	const proxies = `"proxies": {"default": {
		"httpProxy": "http://proxy.example.test:3128",
		"httpsProxy": "http://proxy.example.test:3128",
		"noProxy": "localhost"
	}}`

	for _, tc := range []struct {
		name      string
		config    DockerConfig
		want      string
		wantEmpty bool
	}{
		{
			name:      "nothing",
			want:      "{}",
			wantEmpty: true,
		},
		{
			name:   "proxy only",
			config: DockerConfig{ProxyURL: "http://proxy.example.test:3128", NoProxy: "localhost"},
			want:   "{" + proxies + "}",
		},
		{
			name:   "logins only",
			config: DockerConfig{Logins: logins},
			want:   "{" + auths + "}",
		},
		{
			name: "proxy and logins",
			config: DockerConfig{
				ProxyURL: "http://proxy.example.test:3128",
				NoProxy:  "localhost",
				Logins:   logins,
			},
			want: "{" + auths + "," + proxies + "}",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			content, err := tc.config.JSON()

			// Assert
			require.NoError(t, err)
			assert.JSONEq(t, tc.want, string(content))
			assert.Equal(t, tc.wantEmpty, tc.config.Empty())
		})
	}
}
