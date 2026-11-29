// Package pager shows long text one screen at a time.
package pager

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams"
	"golang.org/x/term"
)

const (
	more  = "-- more (any key) --"
	ctrlC = 3
)

// errInterrupted is returned on Ctrl+C.
var errInterrupted = errors.New("interrupted")

// Show writes text to s.Err, a screen per key press on a terminal; nothing can be skipped.
func Show(s *iostreams.Streams, text string) error {
	in, out, ok := terminals(s)
	if !ok {
		fmt.Fprint(s.Err, text)
		return nil
	}

	screens := screensFor(out, text)
	for i, screen := range screens {
		fmt.Fprint(out, screen)
		if i == len(screens)-1 {
			break
		}
		if err := waitKey(in, out); err != nil {
			return err
		}
	}
	return nil
}

// terminals returns s's In and Err, ok only when both are terminals.
func terminals(s *iostreams.Streams) (*os.File, *os.File, bool) {
	in, inOK := s.In.(*os.File)
	out, outOK := s.Err.(*os.File)
	ok := inOK && outOK && term.IsTerminal(int(in.Fd())) && term.IsTerminal(int(out.Fd()))
	return in, out, ok
}

// screensFor splits text into screens that fit out, leaving a row for the more line.
func screensFor(out *os.File, text string) []string {
	width, height, err := term.GetSize(int(out.Fd()))
	if err != nil {
		return []string{text}
	}
	return pages(text, height-1, width)
}

// waitKey shows the more line until a key is pressed.
func waitKey(in, out *os.File) error {
	fmt.Fprint(out, more)
	defer fmt.Fprint(out, "\r"+strings.Repeat(" ", len(more))+"\r")

	if readKey(in) == ctrlC {
		return errInterrupted
	}
	return nil
}

// readKey reads one key press in raw mode; 0 when in can't go raw.
func readKey(in *os.File) byte {
	state, err := term.MakeRaw(int(in.Fd()))
	if err != nil {
		return 0
	}
	defer func() { _ = term.Restore(int(in.Fd()), state) }()

	// Fits an escape sequence, so no arrow key bytes are left over
	key := make([]byte, 16)
	if n, _ := in.Read(key); n > 0 {
		return key[0]
	}
	return 0
}

// pages splits text into screens of at most rows rows.
func pages(text string, rows, width int) []string {
	var screens []string
	var screen strings.Builder
	used := 0
	for line := range strings.Lines(text) {
		lineRows := rowsOf(line, width)
		if used > 0 && used+lineRows > max(rows, 1) {
			screens = append(screens, screen.String())
			screen.Reset()
			used = 0
		}
		screen.WriteString(line)
		used += lineRows
	}
	if screen.Len() > 0 {
		screens = append(screens, screen.String())
	}
	return screens
}

// rowsOf returns the terminal rows line takes when wrapped at width.
func rowsOf(line string, width int) int {
	width = max(width, 1)
	runes := utf8.RuneCountInString(strings.TrimSuffix(line, "\n"))
	return max(1, (runes+width-1)/width)
}
