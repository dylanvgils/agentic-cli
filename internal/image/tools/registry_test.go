package tools

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRegistry_Names(t *testing.T) {
	// Arrange
	registry := testRegistry()

	// Act
	names := registry.Names()

	// Assert
	assert.Equal(t, []string{"claude", "copilot", "opencode"}, names)
}

func TestRegistry_Know(t *testing.T) {
	for _, tc := range []struct {
		name      string
		tool      string
		wantErr   string
		wantNames []string
	}{
		{
			name:      "adds a custom tool's name",
			tool:      "testtool",
			wantNames: []string{"claude", "copilot", "opencode", "testtool"},
		},
		{
			name:      "refuses a built-in name",
			tool:      "claude",
			wantErr:   `tool "claude" is built in and can't be redefined`,
			wantNames: []string{"claude", "copilot", "opencode"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			registry := testRegistry()

			// Act
			err := registry.Know(tc.tool)

			// Assert
			if tc.wantErr != "" {
				require.EqualError(t, err, tc.wantErr)
			} else {
				require.NoError(t, err)
			}
			names := registry.Names()
			assert.Equal(t, tc.wantNames, names)
		})
	}
}

func TestRegistry_Knows(t *testing.T) {
	registry := testRegistry()
	require.NoError(t, registry.Know("testtool"))

	for _, tc := range []struct {
		name string
		tool string
		want bool
	}{
		{name: "a built-in tool", tool: "claude", want: true},
		{name: "a stored tool", tool: "testtool", want: true},
		{name: "not an unknown tool", tool: "bogus"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			known := registry.Knows(tc.tool)

			// Assert
			assert.Equal(t, tc.want, known)
		})
	}
}

func TestRegistry_Builtin_returnsCopy(t *testing.T) {
	// Arrange
	registry := NewRegistry(Tool{
		Name: "example",
		Runtime: Runtime{
			Mounts: []string{"example-volume:/data"},
		},
	})
	first, _ := registry.Builtin("example")

	// Act
	first.Runtime.Mounts[0] = "changed:/data"
	second, _ := registry.Builtin("example")

	// Assert
	assert.Equal(t, []string{"example-volume:/data"}, second.Runtime.Mounts)
}

func TestRegistry_Builtin(t *testing.T) {
	registry := testRegistry()
	require.NoError(t, registry.Know("testtool"))

	for _, tc := range []struct {
		name   string
		tool   string
		want   Tool
		wantOK bool
	}{
		{
			name:   "returns a built-in tool",
			tool:   "claude",
			want:   Tool{Name: "claude"},
			wantOK: true,
		},
		{name: "leaves out a custom tool", tool: "testtool"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			got, ok := registry.Builtin(tc.tool)

			// Assert
			assert.Equal(t, tc.wantOK, ok)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestRegistry_Check(t *testing.T) {
	registry := testRegistry()

	t.Run("known tool passes", func(t *testing.T) {
		// Act
		err := registry.Check("claude")

		// Assert
		require.NoError(t, err)
	})

	t.Run("unknown tool lists the known ones", func(t *testing.T) {
		// Act
		err := registry.Check("bogus")

		// Assert
		require.EqualError(t, err, "unknown tool \"bogus\", available: "+strings.Join(registry.Names(), ", ")+"; build a project's own tool in that project first")
	})
}

func TestRegistry_ImageName(t *testing.T) {
	registry := testRegistry()

	for _, tc := range []struct {
		name      string
		namespace string
		want      string
	}{
		{
			name:      "known tool with default namespace",
			namespace: "agentic",
			want:      "agentic-claude",
		},
		{
			name:      "known tool with custom namespace",
			namespace: "myproject",
			want:      "myproject-claude",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			image, err := registry.ImageName(tc.namespace, "claude")

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tc.want, image)
		})
	}

	for _, namespace := range []string{
		"example/agentic",
		"registry.example.test:5000/agentic",
		"Agentic",
		"agentic@sha256",
		"-agentic",
		"",
	} {
		t.Run(fmt.Sprintf("refuses %q", namespace), func(t *testing.T) {
			// Act
			_, err := registry.ImageName(namespace, "claude")

			// Assert
			require.EqualError(t, err, fmt.Sprintf("invalid namespace %q: use lowercase letters and digits, separated by '.', '_' or '-'", namespace))
		})
	}

	t.Run("unknown tool returns error", func(t *testing.T) {
		// Act
		_, err := registry.ImageName("agentic", "bogus")

		// Assert
		require.EqualError(t, err, "unknown tool \"bogus\", available: claude, copilot, opencode; build a project's own tool in that project first")
	})
}

func TestRegistry_ParseImageName(t *testing.T) {
	registry := testRegistry()

	for _, tc := range []struct {
		name          string
		image         string
		wantNamespace string
		wantTool      string
	}{
		{
			name:          "default namespace and known tool",
			image:         "agentic-claude",
			wantNamespace: "agentic",
			wantTool:      "claude",
		},
		{
			name:          "custom namespace and known tool",
			image:         "myproject-copilot",
			wantNamespace: "myproject",
			wantTool:      "copilot",
		},
		{
			name:          "multi-segment namespace",
			image:         "my-long-project-opencode",
			wantNamespace: "my-long-project",
			wantTool:      "opencode",
		},
		{
			name:  "unknown tool returns empty",
			image: "agentic-bogus",
		},
		{
			name:  "no dash returns empty",
			image: "claude",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			namespace, tool := registry.ParseImageName(tc.image)

			// Assert
			assert.Equal(t, tc.wantNamespace, namespace)
			assert.Equal(t, tc.wantTool, tool)
		})
	}
}
