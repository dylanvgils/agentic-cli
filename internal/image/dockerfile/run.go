package dockerfile

import (
	"fmt"
	"strings"
)

const (
	// startContinuation is a line continuation at the start of a RUN block, with no leading space.
	startContinuation = "\\\n  "
	// continuation is a Dockerfile line continuation with a 2-space indent.
	continuation = " \\\n  "
	// blankContinuation produces a blank continuation line to visually separate blocks.
	blankContinuation = continuation + startContinuation
)

// Block is a group of related lines within a Run directive, with an optional shell Comment; set Chain to join Lines with && instead of plain \ continuation.
type Block struct {
	Comment string
	Lines   []string
	Chain   bool
}

// Run is a RUN directive: use Blocks for && logical groups (blank-line separated) or Command for a single pre-formatted string.
type Run struct {
	Command string
	Blocks  []Block
}

func (r Run) Render() string {
	if len(r.Blocks) > 0 {
		return r.renderBlocks()
	}
	return r.renderCommand()
}

func (r Run) renderBlocks() string {
	var sb strings.Builder

	sb.WriteString("RUN ")
	for i, block := range r.Blocks {
		writeBlockStart(&sb, i, block.Comment)

		lineSep := continuation
		if block.Chain {
			lineSep = continuation + "&& "
		}
		lines := strings.Join(block.Lines, lineSep)
		sb.WriteString(lines)
	}

	return sb.String()
}

// writeBlockStart writes what comes before block i's lines: its comment, and for every block but the first the && that
// chains it to the previous one.
func writeBlockStart(sb *strings.Builder, i int, comment string) {
	if i == 0 {
		if comment != "" {
			fmt.Fprintf(sb, "%s# %s\n  ", startContinuation, comment)
		}
		return
	}

	if comment != "" {
		fmt.Fprintf(sb, "%s# %s\n  ", blankContinuation, comment)
	} else {
		sb.WriteString(continuation)
	}
	sb.WriteString("&& ")
}

func (r Run) renderCommand() string {
	return "RUN " + r.Command
}
