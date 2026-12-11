// Package agentichome owns the files agentic keeps in $AGENTIC_HOME: agentic.json, state.json and the custom-installs store.
package agentichome

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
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
	return loadJSON[Config](ConfigFile(toolHome))
}

// LogRetention returns how long log dirs are kept: log_retention_days, else the default.
func (c *Config) LogRetention() time.Duration {
	days := c.LogRetentionDays
	if days <= 0 {
		days = defaultLogRetentionDays
	}
	return time.Duration(days) * 24 * time.Hour
}

// CheckTool refuses a tool agentic.json in toolHome disallows, or any when the file is unreadable.
func CheckTool(toolHome, tool string) error {
	path := ConfigFile(toolHome)
	cfg, err := LoadConfig(toolHome)
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	if cfg.AllowedTools.Allows(tool) {
		return nil
	}

	allowed := strings.Join(cfg.AllowedTools, ", ")
	return fmt.Errorf("%s is not allowed on this machine: allowed_tools in %s allows only %s", tool, path, allowed)
}

// ConfigFile returns the path of agentic.json, which must never be mounted into a container.
func ConfigFile(toolHome string) string {
	return filepath.Join(toolHome, "agentic.json")
}

// loadJSON reads the JSON file at path into a T, an empty one when the file does not exist.
func loadJSON[T any](path string) (*T, error) {
	var v T
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return &v, nil
	}
	if err != nil {
		return nil, err
	}

	if err := json.Unmarshal(data, &v); err != nil {
		return nil, err
	}
	return &v, nil
}
