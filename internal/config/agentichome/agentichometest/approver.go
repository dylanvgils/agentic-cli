// Package agentichometest has a fake approver and config fixtures for tests of code that checks config files.
package agentichometest

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
)

// Approver records what it was asked and answers with TrustErr and ApproveErr; nil approves.
type Approver struct {
	TrustErr   error
	ApproveErr error

	TrustAsked []string
	// SettingsAsked holds the keys of each ApproveSettings call
	SettingsAsked [][]string
	// RemovedAsked holds the removed file of each ApproveSettings call, "" for none
	RemovedAsked []string
}

// Refusing returns an Approver that refuses every dir and setting change.
func Refusing() *Approver {
	return &Approver{
		TrustErr:   errors.New("directory not trusted"),
		ApproveErr: errors.New("settings not approved"),
	}
}

// TrustDir records dir and returns TrustErr.
func (a *Approver) TrustDir(dir string) error {
	a.TrustAsked = append(a.TrustAsked, dir)
	return a.TrustErr
}

// ApproveSettings records the changed keys and the removed file, and returns ApproveErr.
func (a *Approver) ApproveSettings(layer agenticrc.Layer, changed []agenticrc.GuardedSetting) error {
	var keys []string
	for _, setting := range changed {
		keys = append(keys, setting.Key)
	}
	a.SettingsAsked = append(a.SettingsAsked, keys)
	a.RemovedAsked = append(a.RemovedAsked, layer.Removed)
	return a.ApproveErr
}

// CustomInstallLayer returns a config file with an unapproved custom install.
func CustomInstallLayer(t *testing.T) agenticrc.Layer {
	t.Helper()
	rc := &agenticrc.Config{}
	rc.Build.CustomInstalls = []agenticrc.CustomInstall{{Name: "helm", Run: []string{"true"}}}
	return agenticrc.Layer{Path: filepath.Join(t.TempDir(), ".agenticrc.toml"), Config: rc}
}
