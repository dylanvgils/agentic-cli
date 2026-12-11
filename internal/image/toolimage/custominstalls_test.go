package toolimage

import (
	"strings"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	df "github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
	"github.com/stretchr/testify/assert"
)

func Test_customInstallsStage(t *testing.T) {
	t.Run("builds from prev stage with pipefail so a failed curl in a pipeline fails the build", func(t *testing.T) {
		// Act
		stage := customInstallsStage("base", []agenticrc.CustomInstall{
			{Name: "helm", Run: []string{"curl -fsSL https://get.helm.sh | bash"}},
		})

		// Assert
		assert.Equal(t, df.From{Image: "base", As: "custom-installs"}, stage.From)
		assert.Contains(t, renderStage(stage), `SHELL ["/bin/bash", "-o", "pipefail", "-c"]`)
	})

	for _, tc := range []struct {
		name     string
		installs []agenticrc.CustomInstall
		wantRuns int
		want     []string
	}{
		{
			name:     "single entry with one line renders one RUN with name comment",
			installs: []agenticrc.CustomInstall{{Name: "helm", Run: []string{"curl -fsSL https://get.helm.sh | bash"}}},
			wantRuns: 1,
			want:     []string{"# helm", "curl -fsSL https://get.helm.sh | bash"},
		},
		{
			name: "single entry with multiple lines chains them with &&",
			installs: []agenticrc.CustomInstall{
				{Name: "helm", Run: []string{"curl -fsSL https://get.helm.sh -o /tmp/get-helm.sh", "bash /tmp/get-helm.sh"}},
			},
			wantRuns: 1,
			want:     []string{"/tmp/get-helm.sh \\\n  && bash /tmp/get-helm.sh"},
		},
		{
			name: "multiple entries each get their own RUN",
			installs: []agenticrc.CustomInstall{
				{Name: "helm", Run: []string{"true"}},
				{Name: "golangci-lint", Run: []string{"true"}},
			},
			wantRuns: 2,
			want:     []string{"# helm", "# golangci-lint"},
		},
		{
			name: "empty installs renders no RUN",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			result := renderStage(customInstallsStage("base", tc.installs))

			// Assert
			assert.Equal(t, tc.wantRuns, strings.Count(result, "RUN "))
			for _, want := range tc.want {
				assert.Contains(t, result, want)
			}
		})
	}
}
