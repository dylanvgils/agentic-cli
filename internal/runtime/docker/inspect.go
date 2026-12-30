package docker

import (
	"encoding/json"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

type imageInspectResult struct {
	ID     string `json:"Id"`
	Config struct {
		User   string            `json:"User"`
		Env    []string          `json:"Env"`
		Labels map[string]string `json:"Labels"`
	} `json:"Config"`
	RootFS struct {
		Layers []string `json:"Layers"`
	} `json:"RootFS"`
}

// inspectImage returns nil, nil only when Docker says name does not exist.
func (c *Client) inspectImage(name string) (*imageInspectResult, error) {
	out, err := c.run("inspect", arg("format", "{{json .}}"), name)
	if isMissingImage(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	out = strings.TrimSpace(out)
	var result imageInspectResult
	if err := json.Unmarshal([]byte(out), &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// isMissingImage reports whether err means no such image; case differs per version.
func isMissingImage(err error) bool {
	if err == nil {
		return false
	}
	text := strings.ToLower(err.Error())
	return strings.Contains(text, "no such object") || strings.Contains(text, "no such image")
}

// containerHome returns the sandbox.ToolHomeEnv entry of env, the first one when several, else "/root".
func containerHome(env []string) string {
	for _, entry := range env {
		if home, ok := strings.CutPrefix(entry, sandbox.ToolHomeEnv+"="); ok {
			return home
		}
	}
	return "/root"
}
