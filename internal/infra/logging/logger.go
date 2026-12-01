package logging

import (
	"fmt"
	"io"
	"sync"

	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams"
)

const prefix = "agentic: "

// Logger writes messages to the user on its Streams' Err: steps, details and agentic-prefixed lines. Safe for
// concurrent use.
type Logger struct {
	mutex   sync.Mutex
	streams *iostreams.Streams
	style   iostreams.Style

	// pending is set once an agentic-prefixed line is written and cleared by Blank.
	pending bool
}

// New returns a Logger writing to s.Err in its Err style.
func New(s *iostreams.Streams) *Logger {
	return &Logger{
		streams: s,
		style:   s.ErrStyle(),
	}
}

// Step writes an "=>" item line.
func (l *Logger) Step(name string) {
	l.write("=> "+name+"\n", false)
}

// Stepf writes a formatted "=>" item line.
func (l *Logger) Stepf(format string, args ...any) {
	l.Step(fmt.Sprintf(format, args...))
}

// StepNote writes an "=>" item line followed by a dimmed " - note".
func (l *Logger) StepNote(name, note string) {
	l.write("=> "+name+l.style.Dim(" - "+note)+"\n", false)
}

// Detail writes an indented line under a step.
func (l *Logger) Detail(msg string) {
	l.write("   "+msg+"\n", false)
}

// Detailf writes a formatted indented line under a step.
func (l *Logger) Detailf(format string, args ...any) {
	l.Detail(fmt.Sprintf(format, args...))
}

// Dimmed writes a dimmed indented line under a step.
func (l *Logger) Dimmed(msg string) {
	l.Detail(l.style.Dim(msg))
}

// Added writes a green indented line under a step.
func (l *Logger) Added(msg string) {
	l.Detail(l.style.Green(msg))
}

// Removed writes a red indented line under a step.
func (l *Logger) Removed(msg string) {
	l.Detail(l.style.Red(msg))
}

// To returns a Logger with l's style writing to w.
func (l *Logger) To(w io.Writer) *Logger {
	return &Logger{
		streams: iostreams.New(l.streams.In, l.streams.Out, w),
		style:   l.style,
	}
}

// Info writes an agentic-prefixed message.
func (l *Logger) Info(msg string) {
	l.write(msg+"\n", true)
}

// Infof writes a formatted agentic-prefixed message.
func (l *Logger) Infof(format string, args ...any) {
	l.Info(fmt.Sprintf(format, args...))
}

// Error writes an agentic-prefixed error, for the failure that ends the command.
func (l *Logger) Error(msg string) {
	l.write("error: "+msg+"\n", true)
}

// Errorf writes a formatted agentic-prefixed error.
func (l *Logger) Errorf(format string, args ...any) {
	l.Error(fmt.Sprintf(format, args...))
}

// Warn writes an agentic-prefixed warning.
func (l *Logger) Warn(msg string) {
	l.write("warning: "+msg+"\n", true)
}

// Warnf writes a formatted agentic-prefixed warning.
func (l *Logger) Warnf(format string, args ...any) {
	l.Warn(fmt.Sprintf(format, args...))
}

// Blank writes a blank line; Separate is the conditional form.
func (l *Logger) Blank() {
	l.mutex.Lock()
	defer l.mutex.Unlock()

	l.blank()
}

// Separate writes a blank line if agentic-prefixed lines came since the last one.
func (l *Logger) Separate() {
	l.mutex.Lock()
	defer l.mutex.Unlock()

	if l.pending {
		l.blank()
	}
}

// Prompt writes an agentic-prefixed question with no trailing newline.
func (l *Logger) Prompt(msg string) {
	l.write(msg, true)
}

// Promptf writes a formatted agentic-prefixed question with no trailing newline.
func (l *Logger) Promptf(format string, args ...any) {
	l.Prompt(fmt.Sprintf(format, args...))
}

// write writes text to Err under the lock, after the agentic prefix when prefixed.
func (l *Logger) write(text string, prefixed bool) {
	l.mutex.Lock()
	defer l.mutex.Unlock()

	if prefixed {
		l.pending = true
		text = l.label() + text
	}
	fmt.Fprint(l.streams.Err, text)
}

// blank writes a blank line and clears pending; the caller holds the lock.
func (l *Logger) blank() {
	fmt.Fprintln(l.streams.Err)
	l.pending = false
}

// label returns the dimmed agentic prefix.
func (l *Logger) label() string {
	return l.style.Dim(prefix)
}
