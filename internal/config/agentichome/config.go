// Package agentichome owns the files agentic keeps in $AGENTIC_HOME: agentic.json, state.json and the custom-installs store.
package agentichome

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/infra/hostfs"
)

// defaultLogRetentionDays is how long log dirs are kept when agentic.json sets no retention.
const defaultLogRetentionDays = 3

// Config holds the machine-wide settings users edit in $AGENTIC_HOME/agentic.json; agentic never writes it.
type Config struct {
	Registry         string             `json:"registry,omitempty"`
	DockerContext    string             `json:"docker_context,omitempty"`
	LogRetentionDays int                `json:"log_retention_days,omitempty"`
	AllowedTools     agenticrc.ToolList `json:"allowed_tools,omitempty"`
}

// LoadConfig reads $AGENTIC_HOME/agentic.json, returning an empty Config if the file does not exist.
func LoadConfig(toolHome string) (*Config, error) {
	path := ConfigFile(toolHome)
	cfg, err := hostfs.LoadJSON[Config](path)
	if err != nil {
		return nil, err
	}
	return &cfg, nil
}

// LogRetention returns how long log dirs are kept: log_retention_days, else the default.
func (c *Config) LogRetention() time.Duration {
	days := c.LogRetentionDays
	if days <= 0 {
		days = defaultLogRetentionDays
	}
	return time.Duration(days) * 24 * time.Hour
}

// CheckTool refuses a tool that project or agentic.json in toolHome disallows, or any when the file is unreadable.
func CheckTool(toolHome string, project agenticrc.Project, tool string) error {
	path := ConfigFile(toolHome)
	cfg, err := LoadConfig(toolHome)
	if err != nil {
		return err
	}
	if cfg.AllowedTools.Allows(tool) {
		return project.CheckTool(tool)
	}

	allowed := strings.Join(cfg.AllowedTools, ", ")
	return fmt.Errorf("%s is not allowed on this machine: allowed_tools in %s allows only %s", tool, path, allowed)
}

// AllowedTools returns the names CheckTool allows, or an error when none is left or agentic.json is unreadable.
func AllowedTools(toolHome string, rc *agenticrc.Config, names []string) ([]string, error) {
	cfg, err := LoadConfig(toolHome)
	if err != nil {
		return nil, err
	}

	var allowed []string
	for _, name := range names {
		if cfg.AllowedTools.Allows(name) && rc.Run.AllowedTools.Allows(name) {
			allowed = append(allowed, name)
		}
	}
	if len(allowed) == 0 {
		return nil, errors.New("allowed_tools allows no tool to build")
	}
	return allowed, nil
}

// ConfigFile returns the path of agentic.json, which must never be mounted into a container.
func ConfigFile(toolHome string) string {
	return filepath.Join(toolHome, "agentic.json")
}
