package toolimage

import (
	"embed"

	"github.com/dylanvgils/agentic-cli/internal/image/script"
)

// scriptFS holds the builder's scripts.
//
//go:embed scripts/*.sh
var scriptFS embed.FS

// renderScript renders script name with vars as lines.
func renderScript(name string, vars any) []string {
	text := scriptText(name)
	return script.Render(name, text, vars)
}

// scriptText returns script name; it panics on an unknown name.
func scriptText(name string) string {
	data, err := scriptFS.ReadFile("scripts/" + name)
	if err != nil {
		panic(err)
	}
	return string(data)
}
