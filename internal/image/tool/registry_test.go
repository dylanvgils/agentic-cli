package tool

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRegistry_Names(t *testing.T) {
	// Act
	names := testRegistry().Names()

	// Assert
	assert.Equal(t, []string{"claude", "copilot", "opencode"}, names)
}

func TestRegistry_Get(t *testing.T) {
	// Act
	got, ok := testRegistry().Get("copilot")

	// Assert
	assert.True(t, ok)
	assert.Equal(t, "copilot", got.Name)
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
		require.EqualError(t, err, "unknown tool \"bogus\", available: "+strings.Join(registry.Names(), ", "))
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
			image, err := registry.ImageName("claude", tc.namespace)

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
			_, err := registry.ImageName("claude", namespace)

			// Assert
			require.EqualError(t, err, fmt.Sprintf("invalid namespace %q: use lowercase letters and digits, separated by '.', '_' or '-'", namespace))
		})
	}

	t.Run("unknown tool returns error", func(t *testing.T) {
		// Act
		_, err := registry.ImageName("bogus", "agentic")

		// Assert
		require.Error(t, err)
		assert.Contains(t, err.Error(), "bogus")
	})
}

func TestRegistry_ParseImageName(t *testing.T) {
	registry := testRegistry()

	for _, tc := range []struct {
		name          string
		image         string
		wantNamespace string
		wantTool      string
		wantOK        bool
	}{
		{
			name:          "default namespace and known tool",
			image:         "agentic-claude",
			wantNamespace: "agentic",
			wantTool:      "claude",
			wantOK:        true,
		},
		{
			name:          "custom namespace and known tool",
			image:         "myproject-copilot",
			wantNamespace: "myproject",
			wantTool:      "copilot",
			wantOK:        true,
		},
		{
			name:          "multi-segment namespace",
			image:         "my-long-project-opencode",
			wantNamespace: "my-long-project",
			wantTool:      "opencode",
			wantOK:        true,
		},
		{
			name:  "unknown tool returns false",
			image: "agentic-bogus",
		},
		{
			name:  "no dash returns false",
			image: "claude",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			namespace, tool, ok := registry.ParseImageName(tc.image)

			// Assert
			assert.Equal(t, tc.wantOK, ok)
			assert.Equal(t, tc.wantNamespace, namespace)
			assert.Equal(t, tc.wantTool, tool)
		})
	}
}
