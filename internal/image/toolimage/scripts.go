package toolimage

import (
	"embed"

	df "github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
	"github.com/dylanvgils/agentic-cli/internal/image/script"
)

// scriptFS holds the builder's scripts.
//
//go:embed scripts/*.sh
var scriptFS embed.FS

// scriptBlock is the entrypoint block for script name rendered with vars.
func scriptBlock(name string, vars any) df.Block {
	return df.Block{Lines: renderScript(name, vars)}
}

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
