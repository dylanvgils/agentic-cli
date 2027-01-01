// Package agentichome owns the config, state and stores agentic keeps in $AGENTIC_HOME.
package agentichome

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/infra/hostfs"
	"github.com/dylanvgils/agentic-cli/internal/infra/platform"
)

// defaultLogRetentionDays is how long log dirs are kept when agentic.json sets no retention.
const defaultLogRetentionDays = 3

// defaultAptRefreshDays is the apt package age limit when agentic.json sets none.
const defaultAptRefreshDays = 7

// maxDays caps a setting in days, as time.Duration can't hold much more.
const maxDays = 36500

// configSchemaURL is agentic.json's schema, for autocomplete in editors.
const configSchemaURL = "https://dylanvgils.github.io/agentic-cli/schemas/agentic.schema.json"

// Config holds the machine-wide settings in agentic.json, which users edit.
type Config struct {
	Registry          string                  `json:"registry,omitempty"`
	DockerContext     string                  `json:"docker_context,omitempty"`
	LogRetentionDays  int                     `json:"log_retention_days,omitempty"`
	AptRefreshDays    int                     `json:"apt_refresh_days,omitempty"`
	AllowedTools      agenticrc.ToolList      `json:"allowed_tools,omitempty"`
	BlockedWorkspaces []string                `json:"blocked_workspaces,omitempty"`
	Marketplaces      []agenticrc.Marketplace `json:"marketplaces,omitempty"`
}

// LoadConfig reads toolHome's agentic.json, refusing unknown keys.
func LoadConfig(toolHome string) (*Config, error) {
	path := ConfigFile(toolHome)
	data, err := hostfs.LoadJSON[json.RawMessage](path)
	if err != nil {
		return nil, err
	}

	if data == nil {
		return &Config{}, nil
	}

	cfg, err := decodeConfig(data)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}

	return cfg, nil
}

// CreateConfig creates a missing agentic.json without settings, unless toolHome is read-only.
func CreateConfig(toolHome string) error {
	path := ConfigFile(toolHome)

	_, err := os.Lstat(path)
	if err == nil {
		return nil
	}

	if !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	starter := map[string]string{"$schema": configSchemaURL}
	err = hostfs.Data.SaveJSON(path, starter)
	if errors.Is(err, fs.ErrPermission) || errors.Is(err, syscall.EROFS) {
		return nil
	}

	return err
}

// LogRetention returns how long log dirs are kept: log_retention_days, else the default.
func (c *Config) LogRetention() time.Duration {
	return daysOr(c.LogRetentionDays, defaultLogRetentionDays)
}

// AptRefresh returns the apt package age limit: apt_refresh_days, else the default.
func (c *Config) AptRefresh() time.Duration {
	return daysOr(c.AptRefreshDays, defaultAptRefreshDays)
}

// BlockedWorkspaceDirs returns blocked_workspaces with the home dir filled in.
func (c *Config) BlockedWorkspaceDirs() ([]string, error) {
	var dirs []string
	for _, path := range c.BlockedWorkspaces {
		dir, err := platform.ExpandHome(path)
		if err != nil {
			return nil, err
		}

		if !filepath.IsAbs(dir) {
			return nil, fmt.Errorf("blocked_workspaces path %q must be absolute or start with ~", path)
		}

		dirs = append(dirs, filepath.Clean(dir))
	}

	return dirs, nil
}

// CheckTool refuses a tool that project or toolHome's agentic.json disallows.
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

// AllowedTools returns the names CheckTool allows, or an error when none is left.
func AllowedTools(toolHome string, rc *agenticrc.Config, names []string) ([]string, error) {
	cfg, err := LoadConfig(toolHome)
	if err != nil {
		return nil, err
	}

	onMachine := cfg.AllowedTools.Filter(names)
	allowed := rc.Run.AllowedTools.Filter(onMachine)
	if len(allowed) == 0 {
		return nil, errors.New("allowed_tools allows no tool to build")
	}
	return allowed, nil
}

// ConfigFile returns the path of agentic.json, which must never be mounted into a container.
func ConfigFile(toolHome string) string {
	return filepath.Join(toolHome, "agentic.json")
}

// decodeConfig decodes data, accepting only Config's keys and $schema.
func decodeConfig(data []byte) (*Config, error) {
	var file struct {
		Schema string `json:"$schema"`
		Config
	}

	reader := bytes.NewReader(data)
	decoder := json.NewDecoder(reader)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&file); err != nil {
		return nil, err
	}

	return &file.Config, nil
}

// daysOr returns days, at most maxDays, as a duration, or fallback when not positive.
func daysOr(days, fallback int) time.Duration {
	if days <= 0 {
		return time.Duration(fallback) * 24 * time.Hour
	}

	capped := min(days, maxDays)
	return time.Duration(capped) * 24 * time.Hour
}
