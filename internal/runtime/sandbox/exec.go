package sandbox

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"time"

	"github.com/dylanvgils/agentic-cli/internal/infra/cmdlog"
	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams"
)

// Exec runs a runtime's CLI binary from PATH, recording each command to Log with its env values masked.
type Exec struct {
	Bin string
	// NotFound is returned when Bin isn't on PATH
	NotFound error
	Log      *cmdlog.Log
}

// Run executes `<bin> <args>` and returns only stdout; a failure's error holds both streams.
func (e Exec) Run(args ...string) (string, error) {
	return e.RunWithStdin(nil, args...)
}

// RunWithStdin is Run with in piped to stdin; nil reads nothing.
func (e Exec) RunWithStdin(in io.Reader, args ...string) (string, error) {
	cmd, err := e.command(args)
	if err != nil {
		return "", err
	}
	cmd.Stdin = in
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := e.run(cmd, args); err != nil {
		return "", fmt.Errorf("%s %v: %w\n%s%s", e.Bin, args, err, stdout.String(), stderr.String())
	}
	return stdout.String(), nil
}

// RunCombined is Run returning stdout and stderr mixed, in the order they were written.
func (e Exec) RunCombined(args ...string) (string, error) {
	cmd, err := e.command(args)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	if err := e.run(cmd, args); err != nil {
		return "", fmt.Errorf("%s %v: %w\n%s", e.Bin, args, err, buf.String())
	}
	return buf.String(), nil
}

// Attached executes `<bin> <args>` with the default In and Err, stdout on out and env added to its environment; env
// is never recorded.
func (e Exec) Attached(out io.Writer, env []string, args ...string) error {
	cmd, err := e.command(args)
	if err != nil {
		return err
	}
	if len(env) > 0 {
		cmd.Env = append(os.Environ(), env...)
	}
	cmd.Stdin = iostreams.Default().In
	cmd.Stdout = out
	cmd.Stderr = iostreams.Default().Err
	return e.run(cmd, args)
}

// Stream executes `<bin> <args>` with stdout written to w; stderr goes into the error.
func (e Exec) Stream(w io.Writer, args ...string) error {
	cmd, err := e.command(args)
	if err != nil {
		return err
	}
	cmd.Stdout = w
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := e.run(cmd, args); err != nil {
		return fmt.Errorf("%s %v: %w\n%s", e.Bin, args, err, stderr.String())
	}
	return nil
}

// command returns a `<bin> <args>` command for the binary on PATH.
func (e Exec) command(args []string) (*exec.Cmd, error) {
	bin, err := exec.LookPath(e.Bin)
	if err != nil {
		return nil, e.NotFound
	}
	return exec.Command(bin, args...), nil // NOSONAR - the user's own runtime CLI from PATH is intended
}

// run runs cmd, recording `<bin> <args>` with its env values masked, how it ended and how long it took.
func (e Exec) run(cmd *exec.Cmd, args []string) error {
	start := time.Now()
	err := cmd.Run()
	e.Log.Record(e.Bin, RedactEnvArgs(args), start, err)
	return err
}
