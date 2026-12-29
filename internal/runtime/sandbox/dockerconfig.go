package sandbox

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
)

// RegistryLogin logs docker in to Host with a placeholder for the password.
type RegistryLogin struct {
	Host        string
	Username    string
	Placeholder string
}

// DockerConfig is the tool's docker client config.
type DockerConfig struct {
	// ProxyURL is the proxy inner containers and builds use, empty for none
	ProxyURL string
	NoProxy  string
	Logins   []RegistryLogin
}

// dockerConfigFile is DockerConfig as docker's config.json.
type dockerConfigFile struct {
	Auths   map[string]dockerAuth  `json:"auths,omitempty"`
	Proxies map[string]dockerProxy `json:"proxies,omitempty"`
}

// dockerAuth is a login in config.json.
type dockerAuth struct {
	Auth string `json:"auth"`
}

// dockerProxy is a proxy in config.json.
type dockerProxy struct {
	HTTPProxy  string `json:"httpProxy"`
	HTTPSProxy string `json:"httpsProxy"`
	NoProxy    string `json:"noProxy"`
}

// Empty reports whether c sets nothing, so it needs no file.
func (c DockerConfig) Empty() bool {
	return c.ProxyURL == "" && len(c.Logins) == 0
}

// JSON returns c as config.json.
func (c DockerConfig) JSON() ([]byte, error) {
	var file dockerConfigFile
	if c.ProxyURL != "" {
		file.Proxies = map[string]dockerProxy{
			"default": {
				HTTPProxy:  c.ProxyURL,
				HTTPSProxy: c.ProxyURL,
				NoProxy:    c.NoProxy,
			},
		}
	}

	if len(c.Logins) > 0 {
		file.Auths = make(map[string]dockerAuth, len(c.Logins))
	}
	for _, login := range c.Logins {
		auth := []byte(login.Username + ":" + login.Placeholder)
		file.Auths[login.Host] = dockerAuth{Auth: base64.StdEncoding.EncodeToString(auth)}
	}

	content, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode docker config: %w", err)
	}
	return content, nil
}
