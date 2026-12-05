package cli

import (
	"cmp"
	"fmt"
	"io"
	"reflect"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
	"text/tabwriter"
)

// writeTable prints rows in aligned columns, one per string field tagged `table:"HEADER"`, with a dash for each empty
// cell.
func writeTable[T any](out io.Writer, rows []T) error {
	typ := reflect.TypeFor[T]()

	var header []string
	var columns []int
	for i := range typ.NumField() {
		if name := typ.Field(i).Tag.Get("table"); name != "" {
			header = append(header, name)
			columns = append(columns, i)
		}
	}

	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	if _, err := fmt.Fprintln(w, strings.Join(header, "\t")); err != nil {
		return err
	}

	for _, row := range rows {
		v := reflect.ValueOf(row)
		cells := make([]string, len(columns))
		for i, column := range columns {
			cells[i] = cmp.Or(v.Field(column).String(), "-")
		}
		if _, err := fmt.Fprintln(w, strings.Join(cells, "\t")); err != nil {
			return err
		}
	}

	return w.Flush()
}

// writeFields prints v as aligned "key: value" lines, one per string field tagged `field:"key"`, each prefixed by indent
// and skipped when empty.
func writeFields[T any](out io.Writer, indent string, v T) error {
	typ := reflect.TypeFor[T]()
	val := reflect.ValueOf(v)

	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	for i := range typ.NumField() {
		key := typ.Field(i).Tag.Get("field")
		value := val.Field(i).String()
		if key == "" || value == "" {
			continue
		}
		if _, err := fmt.Fprintf(w, "%s%s:\t%s\n", indent, key, value); err != nil {
			return err
		}
	}

	return w.Flush()
}

// logImages prints the summary line of the images about to be verb-ed, named by name; nothing when there are none.
func logImages[T any](verb string, targets []T, name func(T) string) {
	if len(targets) == 0 {
		return
	}
	names := make([]string, len(targets))
	for i, t := range targets {
		names[i] = name(t)
	}
	logging.Infof("%s %d image(s): %s", verb, len(names), strings.Join(names, ", "))
}
