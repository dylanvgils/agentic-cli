package agentichome

import (
	"os"
	"runtime"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/stretchr/testify/require"
)

// symlinkOrSkip creates link pointing at target, skipping the test where symlinks need privileges.
func symlinkOrSkip(t *testing.T, target, link string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on windows")
	}
	require.NoError(t, os.Symlink(target, link))
}

// fakeApprover records what it was asked.
type fakeApprover struct {
	trustErr   error
	approveErr error

	trustAsked    []string
	settingsAsked [][]string
}

func (f *fakeApprover) TrustDir(dir string) error {
	f.trustAsked = append(f.trustAsked, dir)
	return f.trustErr
}

func (f *fakeApprover) ApproveSettings(_ agenticrc.Layer, changed []agenticrc.GuardedSetting) error {
	var keys []string
	for _, setting := range changed {
		keys = append(keys, setting.Key)
	}
	f.settingsAsked = append(f.settingsAsked, keys)
	return f.approveErr
}
