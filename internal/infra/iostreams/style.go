package iostreams

import (
	"io"
	"os"

	"golang.org/x/term"
)

const (
	dimStart   = "\x1b[2m"
	greenStart = "\x1b[32m"
	redStart   = "\x1b[31m"
	colorEnd   = "\x1b[0m"
)

// Style wraps text in ANSI colors when its stream shows them, else leaves it as is.
type Style struct {
	color bool
}

// NewStyle returns a Style that colors only when color is true.
func NewStyle(color bool) Style {
	return Style{color: color}
}

// Dim returns s dimmed.
func (st Style) Dim(s string) string {
	return st.wrap(dimStart, s)
}

// Green returns s in green.
func (st Style) Green(s string) string {
	return st.wrap(greenStart, s)
}

// Red returns s in red.
func (st Style) Red(s string) string {
	return st.wrap(redStart, s)
}

// wrap wraps s in start and the color reset when color is on.
func (st Style) wrap(start, s string) string {
	if !st.color {
		return s
	}
	return start + s + colorEnd
}

// useColor reports whether w is a terminal and NO_COLOR is unset or empty.
func useColor(w io.Writer) bool {
	if os.Getenv("NO_COLOR") != "" {
		return false
	}

	f, ok := w.(*os.File)
	return ok && term.IsTerminal(int(f.Fd()))
}
