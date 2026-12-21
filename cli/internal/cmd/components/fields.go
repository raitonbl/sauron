package components

import (
	"io"
	"strings"
)

// One labelled line of describe: the label, then the value, <none> when empty.
type Field struct {
	Label string
	Value string
}

// Each field on its line, the values aligned two spaces after the longest label and its colon.
func WriteFields(out io.Writer, fields []Field) error {
	width := 0
	for _, f := range fields {
		width = max(width, len(f.Label)+1)
	}
	var b strings.Builder
	for _, f := range fields {
		value := f.Value
		if value == "" {
			value = None
		}
		label := f.Label + ":"
		b.WriteString(label + strings.Repeat(" ", width-len(label)+2) + value + "\n")
	}
	return writeString(out, b.String())
}

// A section's title on its own line, for a table that follows it.
func WriteSection(out io.Writer, title string) error {
	return writeString(out, title+":\n")
}
