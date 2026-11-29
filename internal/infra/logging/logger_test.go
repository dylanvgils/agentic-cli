package logging

import (
	"bytes"
	"fmt"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestLogger_messages covers each message method, plain and f form, on a plain writer.
func TestLogger_messages(t *testing.T) {
	for _, tc := range []struct {
		method string
		write  func(*Logger)
		want   string
	}{
		{method: "Step", write: func(l *Logger) { l.Step("building image") }, want: "=> building image\n"},
		{method: "Stepf", write: func(l *Logger) { l.Stepf("building %s image", "claude") }, want: "=> building claude image\n"},
		{method: "StepNote", write: func(l *Logger) { l.StepNote("run.mounts", "what it does") }, want: "=> run.mounts - what it does\n"},
		{method: "Detail", write: func(l *Logger) { l.Detail("base: java") }, want: "   base: java\n"},
		{method: "Detailf", write: func(l *Logger) { l.Detailf("version: %s", "1.0.0") }, want: "   version: 1.0.0\n"},
		{method: "Note", write: func(l *Logger) { l.Note("what it does") }, want: "   what it does\n"},
		{method: "Added", write: func(l *Logger) { l.Added("+ host") }, want: "   + host\n"},
		{method: "Removed", write: func(l *Logger) { l.Removed("- host") }, want: "   - host\n"},
		{method: "Info", write: func(l *Logger) { l.Info("starting proxy...") }, want: "agentic: starting proxy...\n"},
		{method: "Infof", write: func(l *Logger) { l.Infof("starting %s...", "proxy") }, want: "agentic: starting proxy...\n"},
		{method: "Error", write: func(l *Logger) { l.Error("no docker") }, want: "agentic: error: no docker\n"},
		{method: "Errorf", write: func(l *Logger) { l.Errorf("no %s", "docker") }, want: "agentic: error: no docker\n"},
		{method: "Warn", write: func(l *Logger) { l.Warn("could not sweep") }, want: "agentic: warning: could not sweep\n"},
		{method: "Warnf", write: func(l *Logger) { l.Warnf("could not %s", "sweep") }, want: "agentic: warning: could not sweep\n"},
		{method: "Prompt", write: func(l *Logger) { l.Prompt("update now? [y/N] ") }, want: "agentic: update now? [y/N] "},
		{method: "Promptf", write: func(l *Logger) { l.Promptf("update %s? [y/N] ", "now") }, want: "agentic: update now? [y/N] "},
	} {
		t.Run(tc.method, func(t *testing.T) {
			// Arrange
			var buf bytes.Buffer
			l := newTestLogger(&buf)

			// Act
			tc.write(l)

			// Assert
			assert.Equal(t, tc.want, buf.String())
		})
	}
}

func TestLogger_color(t *testing.T) {
	for _, tc := range []struct {
		method string
		write  func(*Logger)
		want   string
	}{
		{method: "Infof", write: func(l *Logger) { l.Infof("starting %s...", "proxy") }, want: "\x1b[2magentic: \x1b[0mstarting proxy...\n"},
		{method: "StepNote", write: func(l *Logger) { l.StepNote("run.mounts", "what it does") }, want: "=> run.mounts\x1b[2m - what it does\x1b[0m\n"},
		{method: "Note", write: func(l *Logger) { l.Note("what it does") }, want: "   \x1b[2mwhat it does\x1b[0m\n"},
		{method: "Added", write: func(l *Logger) { l.Added("+ host") }, want: "   \x1b[32m+ host\x1b[0m\n"},
		{method: "Removed", write: func(l *Logger) { l.Removed("- host") }, want: "   \x1b[31m- host\x1b[0m\n"},
	} {
		t.Run(tc.method, func(t *testing.T) {
			// Arrange
			var buf bytes.Buffer
			l := newTestLogger(&buf)
			l.color = true

			// Act
			tc.write(l)

			// Assert
			assert.Equal(t, tc.want, buf.String())
		})
	}
}

func TestLogger_To(t *testing.T) {
	for _, color := range []bool{false, true} {
		t.Run(fmt.Sprintf("color %t", color), func(t *testing.T) {
			// Arrange
			var orig, other bytes.Buffer
			l := newTestLogger(&orig)
			l.color = color

			// Act
			to := l.To(&other)
			to.Step("item")

			// Assert
			assert.Equal(t, color, to.color)
			assert.Equal(t, "=> item\n", other.String())
			assert.Empty(t, orig.String())
		})
	}
}

func TestLogger_Blank(t *testing.T) {
	// Arrange
	var buf bytes.Buffer
	l := newTestLogger(&buf)
	l.Infof("starting proxy...")

	// Act
	l.Blank()

	// Assert
	assert.Equal(t, "agentic: starting proxy...\n\n", buf.String())
	assert.False(t, l.pending)
}

func TestLogger_Separate(t *testing.T) {
	t.Run("writes blank line after agentic output", func(t *testing.T) {
		// Arrange
		var buf bytes.Buffer
		l := newTestLogger(&buf)
		l.Infof("starting proxy...")

		// Act
		l.Separate()

		// Assert
		assert.Equal(t, "agentic: starting proxy...\n\n", buf.String())
	})

	t.Run("writes nothing without agentic output", func(t *testing.T) {
		// Arrange
		var buf bytes.Buffer
		l := newTestLogger(&buf)

		// Act
		l.Separate()

		// Assert
		assert.Empty(t, buf.String())
	})

	t.Run("writes only once per batch", func(t *testing.T) {
		// Arrange
		var buf bytes.Buffer
		l := newTestLogger(&buf)
		l.Warnf("could not sweep")
		l.Separate()

		// Act
		l.Separate()

		// Assert
		assert.Equal(t, "agentic: warning: could not sweep\n\n", buf.String())
	})
}

func Test_useColor(t *testing.T) {
	t.Run("non-file writer", func(t *testing.T) {
		// Arrange
		var buf bytes.Buffer

		// Act
		got := useColor(&buf)

		// Assert
		assert.False(t, got)
	})

	t.Run("non-terminal file", func(t *testing.T) {
		// Arrange
		f, err := os.CreateTemp(t.TempDir(), "log")
		require.NoError(t, err)
		defer f.Close() //nolint:errcheck

		// Act
		got := useColor(f)

		// Assert
		assert.False(t, got)
	})

	t.Run("NO_COLOR set", func(t *testing.T) {
		// Arrange
		t.Setenv("NO_COLOR", "1")

		// Act
		got := useColor(os.Stderr)

		// Assert
		assert.False(t, got)
	})
}
