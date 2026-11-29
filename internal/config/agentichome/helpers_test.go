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

// recordApprove returns an ApproveFunc recording the changed keys it was shown into keys and returning err.
func recordApprove(keys *[][]string, err error) ApproveFunc {
	return func(_ agenticrc.Layer, changed []agenticrc.GuardedSetting) error {
		var names []string
		for _, s := range changed {
			names = append(names, s.Key)
		}
		*keys = append(*keys, names)
		return err
	}
}

// recordTrust returns a TrustDirFunc recording the dirs it was asked into dirs and returning err.
func recordTrust(dirs *[]string, err error) TrustDirFunc {
	return func(dir string) error {
		*dirs = append(*dirs, dir)
		return err
	}
}
