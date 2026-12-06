package iostreams

import (
	"io"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSystem(t *testing.T) {
	// Act
	s := System()

	// Assert
	assert.Same(t, os.Stdin, s.In)
	assert.Same(t, os.Stdout, s.Out)
	assert.Same(t, os.Stderr, s.Err)
}

// TestStreams_print covers each print method on the Out stream.
func TestStreams_print(t *testing.T) {
	for _, tc := range []struct {
		method string
		write  func(*Streams)
		want   string
	}{
		{method: "Print", write: func(s *Streams) { s.Print("FROM scratch") }, want: "FROM scratch"},
		{method: "Printf", write: func(s *Streams) { s.Printf("version: %s", "1.0.0") }, want: "version: 1.0.0"},
		{method: "Println", write: func(s *Streams) { s.Println("alias agt=agentic") }, want: "alias agt=agentic\n"},
		{method: "Println without args", write: func(s *Streams) { s.Println() }, want: "\n"},
	} {
		t.Run(tc.method, func(t *testing.T) {
			// Arrange
			s, out := newTestStreams()

			// Act
			tc.write(s)

			// Assert
			assert.Equal(t, tc.want, out.String())
		})
	}
}

func TestStreams_style(t *testing.T) {
	// Arrange
	s, _ := newTestStreams()

	// Act
	out := s.OutStyle()
	err := s.ErrStyle()

	// Assert
	assert.Equal(t, NewStyle(false), out)
	assert.Equal(t, NewStyle(false), err)
}

func TestStreams_IsTerminal(t *testing.T) {
	t.Run("non-file reader", func(t *testing.T) {
		// Arrange
		s, _ := newTestStreams()

		// Act
		got := s.IsTerminal()

		// Assert
		assert.False(t, got)
	})

	t.Run("non-terminal file", func(t *testing.T) {
		// Arrange
		f, err := os.CreateTemp(t.TempDir(), "in")
		require.NoError(t, err)
		defer f.Close() //nolint:errcheck
		s := New(f, io.Discard, io.Discard)

		// Act
		got := s.IsTerminal()

		// Assert
		assert.False(t, got)
	})
}

func TestStreams_ReadHidden(t *testing.T) {
	for _, tc := range []struct {
		name    string
		input   string
		want    string
		wantErr string
	}{
		{
			name:  "reads all piped input",
			input: "secret\n",
			want:  "secret\n",
		},
		{
			name:  "reads input at the limit",
			input: "12345678",
			want:  "12345678",
		},
		{
			name:    "refuses input past the limit",
			input:   "123456789",
			wantErr: "input is larger than 8 bytes",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			s := New(strings.NewReader(tc.input), io.Discard, io.Discard)

			// Act
			data, err := s.ReadHidden(8)

			// Assert
			if tc.wantErr != "" {
				require.EqualError(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, string(data))
		})
	}
}

func TestSetDefault(t *testing.T) {
	// Arrange
	stubDefault(t)
	s, _ := newTestStreams()

	// Act
	SetDefault(s)
	got := Default()

	// Assert
	assert.Same(t, s, got)
}

// Test_packagePrint covers each package print func writing through Default.
func Test_packagePrint(t *testing.T) {
	for _, tc := range []struct {
		name  string
		write func()
		want  string
	}{
		{name: "Print", write: func() { Print("FROM scratch") }, want: "FROM scratch"},
		{name: "Printf", write: func() { Printf("version: %s", "1.0.0") }, want: "version: 1.0.0"},
		{name: "Println", write: func() { Println("alias agt=agentic") }, want: "alias agt=agentic\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			out := stubDefault(t)

			// Act
			tc.write()

			// Assert
			assert.Equal(t, tc.want, out.String())
		})
	}
}

func TestIsTerminal(t *testing.T) {
	// Arrange
	stubDefault(t)

	// Act
	got := IsTerminal()

	// Assert
	assert.False(t, got)
}

func TestTerminalFile(t *testing.T) {
	t.Run("a stream that isn't a file is no terminal", func(t *testing.T) {
		// Act
		f, ok := TerminalFile(strings.NewReader(""))

		// Assert
		assert.Nil(t, f)
		assert.False(t, ok)
	})

	t.Run("a regular file is returned but is no terminal", func(t *testing.T) {
		// Arrange
		file, err := os.CreateTemp(t.TempDir(), "stream")
		require.NoError(t, err)
		defer file.Close() //nolint:errcheck

		// Act
		f, ok := TerminalFile(file)

		// Assert
		assert.Same(t, file, f)
		assert.False(t, ok)
	})
}
