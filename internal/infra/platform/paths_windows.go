//go:build windows

package platform

import (
	"os"
	"path/filepath"
)

// ToolHomeDefault returns the default agentic data directory ($HOME/.agentic on Unix, %APPDATA%\agentic on Windows).
func ToolHomeDefault() string {
	appData := os.Getenv("APPDATA")
	if appData == "" {
		return ".agentic"
	}
	return filepath.Join(appData, "agentic")
}
