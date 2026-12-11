// Package script renders the shell scripts images embed.
package script

import (
	"strings"
	"text/template"

	df "github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
)

// Block renders text as one block.
func Block(name, text string, vars any) df.Block {
	return df.Block{Lines: Render(name, text, vars)}
}

// Render renders template text with vars as lines; it panics on error, as scripts are embedded.
func Render(name, text string, vars any) []string {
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
