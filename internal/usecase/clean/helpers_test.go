package clean

import (
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/image/tools/builtin"
)

// fakeRuntime implements ImageCleaner; a nil field succeeds.
type fakeRuntime struct {
	cleanImage func(string) error
}

func (f *fakeRuntime) CleanImage(image string) error {
	if f.cleanImage == nil {
		return nil
	}
	return f.cleanImage(image)
}

// recordCleans returns a CleanImage func that appends prefix plus each image to cleaned.
func recordCleans(cleaned *[]string, prefix string) func(string) error {
	return func(image string) error {
		*cleaned = append(*cleaned, prefix+image)
		return nil
	}
}

// builtinRegistry returns a registry of the built-in tools.
func builtinRegistry() *tools.Registry {
	builtinTools := builtin.Tools()
	return tools.NewRegistry(builtinTools...)
}

// fakeRuns implements ActiveRuns with the tools and images it holds.
type fakeRuns struct {
	tools  map[string]bool
	images map[string]bool
	// toolsErr, if set, fails RunningTools.
	toolsErr error
	// onImages, if set, runs on each RunningImages call.
	onImages func()
}

func (f fakeRuns) RunningTools() (map[string]bool, error) {
	return f.tools, f.toolsErr
}

func (f fakeRuns) RunningImages() (map[string]bool, error) {
	if f.onImages != nil {
		f.onImages()
	}
	return f.images, nil
}

// failingRuns implements ActiveRuns, failing with err.
type failingRuns struct {
	err error
}

func (f failingRuns) RunningTools() (map[string]bool, error) {
	return nil, f.err
}

func (f failingRuns) RunningImages() (map[string]bool, error) {
	return nil, f.err
}

// customTool returns a valid tool definition named name, installed from url.
func customTool(name, url string) agenticrc.Tool {
	return agenticrc.Tool{
		Name: name,
		Install: agenticrc.ToolInstall{
			URL:            url,
			Checksum:       strings.Repeat("a", 64),
			VersionCommand: name + " --version",
		},
	}
}
