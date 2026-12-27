// Package iostreams owns the process streams: In for input, Out for data, Err for messages and progress.
package iostreams

import (
	"fmt"
	"io"
	"os"
	"strings"
	"sync/atomic"

	"golang.org/x/term"
)

// std is the Streams the package funcs use; empty input and discarded output until a main calls SetDefault.
var std atomic.Pointer[Streams]

// Streams is one set of process streams; treat it as immutable and replace the default with SetDefault.
type Streams struct {
	In  io.Reader // where input comes from, such as prompt answers
	Out io.Writer // where data goes: what a script would pipe, such as tables and dry-run output
	Err io.Writer // where messages and subprocess progress go, kept out of piped data

	outColor bool
	errColor bool
}

func init() {
	std.Store(New(strings.NewReader(""), io.Discard, io.Discard))
}

// New returns Streams over in, out and err, coloring each output that is a terminal unless NO_COLOR is set.
func New(in io.Reader, out, err io.Writer) *Streams {
	return &Streams{
		In:       in,
		Out:      out,
		Err:      err,
		outColor: useColor(out),
		errColor: useColor(err),
	}
}

// System returns the process's own stdin, stdout and stderr, for the mains to make the default.
func System() *Streams {
	return New(os.Stdin, os.Stdout, os.Stderr) //nolint:forbidigo // the one place that names the process streams
}

// Print writes a to Out like fmt.Print, for data such as a Dockerfile.
func (s *Streams) Print(a ...any) {
	fmt.Fprint(s.Out, a...)
}

// Printf writes formatted data to Out.
func (s *Streams) Printf(format string, args ...any) {
	fmt.Fprintf(s.Out, format, args...)
}

// Println writes a and a newline to Out like fmt.Println; with no args it writes a blank line.
func (s *Streams) Println(a ...any) {
	fmt.Fprintln(s.Out, a...)
}

// OutStyle returns the Style for text written to Out.
func (s *Streams) OutStyle() Style {
	return NewStyle(s.outColor)
}

// ErrStyle returns the Style for text written to Err.
func (s *Streams) ErrStyle() Style {
	return NewStyle(s.errColor)
}

// IsTerminal reports whether In is an interactive terminal.
func (s *Streams) IsTerminal() bool {
	// A test's fake terminal is no file
	if in, ok := s.In.(interface{ IsTerminal() bool }); ok {
		return in.IsTerminal()
	}

	_, ok := TerminalFile(s.In)
	return ok
}

// ReadHidden reads a line without echo from a terminal, else up to limit bytes from In.
func (s *Streams) ReadHidden(limit int64) ([]byte, error) {
	var data []byte
	var err error
	if f, ok := TerminalFile(s.In); ok {
		fd := int(f.Fd())
		data, err = term.ReadPassword(fd)
		// The user's Enter isn't echoed either
		fmt.Fprintln(s.Err)
	} else {
		limited := io.LimitReader(s.In, limit+1)
		data, err = io.ReadAll(limited)
	}

	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("input is larger than %d bytes", limit)
	}
	return data, nil
}

// Default returns the Streams the package funcs use.
func Default() *Streams {
	return std.Load()
}

// SetDefault makes s the Streams the package funcs use; mains call it first with System.
func SetDefault(s *Streams) {
	std.Store(s)
}

// Print calls Default().Print.
func Print(a ...any) {
	Default().Print(a...)
}

// Printf calls Default().Printf.
func Printf(format string, args ...any) {
	Default().Printf(format, args...)
}

// Println calls Default().Println.
func Println(a ...any) {
	Default().Println(a...)
}

// IsTerminal calls Default().IsTerminal.
func IsTerminal() bool {
	return Default().IsTerminal()
}

// TerminalFile returns stream as a file when it is one, ok only when that file is a terminal.
func TerminalFile(stream any) (*os.File, bool) {
	f, isFile := stream.(*os.File)
	if !isFile {
		return nil, false
	}
	fd := int(f.Fd())
	return f, term.IsTerminal(fd)
}
