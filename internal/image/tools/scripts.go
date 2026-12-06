package tools

import (
	"embed"
	"strings"
	"text/template"

	df "github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
)

// scriptFS holds the entrypoint shell snippets, each rendered with its own vars struct.
//
//go:embed scripts/*.sh
var scriptFS embed.FS

// scriptBlock is the entrypoint block for script name rendered with vars.
func scriptBlock(name string, vars any) df.Block {
	return df.Block{Lines: renderScript(name, vars)}
}

// renderScript renders script name from scriptFS as lines. It panics on error, as the scripts are embedded and a test
// renders each one.
func renderScript(name string, vars any) []string {
	tmpl := template.Must(template.New(name).
		Funcs(template.FuncMap{"join": strings.Join}).
		ParseFS(scriptFS, "scripts/"+name))
	var sb strings.Builder
	if err := tmpl.Execute(&sb, vars); err != nil {
		panic(err)
	}

	script := strings.TrimSuffix(sb.String(), "\n")
	return strings.Split(script, "\n")
}
