package clean

import (
	"github.com/dylanvgils/agentic-cli/internal/image/tool"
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

// testRegistry returns a registry of tools with only names.
func testRegistry() *tool.Registry {
	return tool.NewRegistry(
		tool.Tool{Name: "claude"},
		tool.Tool{Name: "copilot"},
		tool.Tool{Name: "opencode"},
	)
}
