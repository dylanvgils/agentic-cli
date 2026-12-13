package tools

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRuntime_InstructionsHostPath(t *testing.T) {
	// Arrange
	c := Runtime{InstructionsFile: "example/data/NOTES.md"}

	// Act
	got := c.InstructionsHostPath("/home/test")

	// Assert
	assert.Equal(t, filepath.Join("/home/test", ToolsDirName, "example", "data", "NOTES.md"), got)
}

func TestRuntime_WriteInstructions(t *testing.T) {
	// Arrange
	dir := t.TempDir()
	c := Runtime{InstructionsFile: "example/data/NOTES.md"}

	// Act
	err := c.WriteInstructions(dir, "# Environment\n")

	// Assert
	require.NoError(t, err)
	got, err := os.ReadFile(filepath.Join(dir, ToolsDirName, "example", "data", "NOTES.md"))
	require.NoError(t, err)
	assert.Contains(t, string(got), "\n# Environment\n")
}

func TestTool_SupportsMarketplaces(t *testing.T) {
	for _, tc := range []struct {
		name   string
		script string
		want   bool
	}{
		{name: "a tool with a marketplaces script supports them", script: "echo test", want: true},
		{name: "a tool without one doesn't"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			spec := Tool{Build: Build{MarketplacesScript: tc.script}}

			// Act
			got := spec.SupportsMarketplaces()

			// Assert
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestTool_clone_copiesEverySlice(t *testing.T) {
	// Arrange
	newTool := func() Tool {
		var tool Tool
		walkSlices(t, reflect.ValueOf(&tool).Elem(), "Tool", func(field reflect.Value, name string) {
			elem := nonZeroValue(t, field.Type().Elem(), name)
			empty := reflect.MakeSlice(field.Type(), 0, 1)
			field.Set(reflect.Append(empty, elem))
		})
		tool.Name = "example"
		return tool
	}
	want := newTool()
	registry := NewRegistry(newTool())
	got, _ := registry.Get("example")
	edited := 0

	// Act
	walkSlices(t, reflect.ValueOf(&got).Elem(), "Tool", func(field reflect.Value, _ string) {
		field.Index(0).SetZero()
		edited++
	})
	result, _ := registry.Get("example")

	// Assert
	require.Positive(t, edited)
	assert.NotEqual(t, want, got)
	assert.Equal(t, want, result, "Tool.clone() shares a slice with the registry")
}

// walkSlices calls visit for every slice field of struct v, at any depth; other kinds than string, bool and struct fail.
func walkSlices(t *testing.T, v reflect.Value, path string, visit func(field reflect.Value, name string)) {
	t.Helper()
	for i := range v.NumField() {
		field := v.Field(i)
		name := path + "." + v.Type().Field(i).Name
		switch field.Kind() {
		case reflect.Slice:
			visit(field, name)
		case reflect.Struct:
			walkSlices(t, field, name, visit)
		case reflect.String, reflect.Bool:
		default:
			t.Fatalf("%s is a %s, which Tool.clone() may not copy; update clone() and this test", name, field.Kind())
		}
	}
}

// nonZeroValue returns a non-zero typ; kinds slices.Clone copies only shallowly fail.
func nonZeroValue(t *testing.T, typ reflect.Type, name string) reflect.Value {
	t.Helper()
	v := reflect.New(typ).Elem()
	switch typ.Kind() {
	case reflect.String:
		v.SetString("test-value")
	case reflect.Bool:
		v.SetBool(true)
	case reflect.Struct:
		for i := range typ.NumField() {
			field := typ.Field(i)
			value := nonZeroValue(t, field.Type, name+"."+field.Name)
			v.Field(i).Set(value)
		}
	default:
		t.Fatalf("%s holds a %s, which slices.Clone shares; update Tool.clone() and this test", name, typ.Kind())
	}
	return v
}
