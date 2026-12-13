package buildsteps

import (
	"strings"
	"text/template"

	df "github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
)

// ScriptBlock renders text as one block.
func ScriptBlock(name, text string, vars any) df.Block {
	return df.Block{Lines: RenderScript(name, text, vars)}
}

// RenderScript renders template text with vars as lines; it panics on error, as scripts are embedded.
func RenderScript(name, text string, vars any) []string {
	tmpl := template.New(name)
	tmpl.Funcs(template.FuncMap{"join": strings.Join})
	if _, err := tmpl.Parse(text); err != nil {
		panic(err)
	}
	var sb strings.Builder
	if err := tmpl.Execute(&sb, vars); err != nil {
		panic(err)
	}

	script := strings.TrimSuffix(sb.String(), "\n")
	return strings.Split(script, "\n")
}
