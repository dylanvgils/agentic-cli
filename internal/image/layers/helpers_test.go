package layers

import (
	"os"
	"strings"
	"testing"

	df "github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
	"github.com/stretchr/testify/require"
)

// renderStage renders stage alone.
func renderStage(stage df.Stage) string {
	return df.File{Stages: []df.Stage{stage}}.Render()
}

// printVars is a scripttest probe that prints NAME=value for each var.
func printVars(names ...string) string {
	return `for name in ` + strings.Join(names, " ") + `; do echo "$name=${!name:-}"; done`
}

// readFile returns path's content.
func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)

	return string(data)
}

// resetFiles removes paths a previous subtest left behind.
func resetFiles(t *testing.T, paths ...string) {
	t.Helper()
	for _, path := range paths {
		require.NoError(t, os.RemoveAll(path))
	}
}
