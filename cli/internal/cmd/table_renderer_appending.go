package cmd

import (
	"fmt"
	"io"
	"strings"
)

// appendingTableRenderer writes the table as a log: every row once, then one more whenever its
// status or step changes, and the footer after each finished row. No cursor codes.
type appendingTableRenderer struct {
	tableFormatter
	out      io.Writer
	listed   bool
	printed  map[*progressRow]printedCells
	finished int
	draining bool
	err      error
}

type printedCells struct {
	status string
	step   int
}

func newAppendingTableRenderer(out io.Writer) *appendingTableRenderer {
	return &appendingTableRenderer{out: out, printed: map[*progressRow]printedCells{}}
}

func (r *appendingTableRenderer) draw(t *progressTable) {
	if r.err != nil || len(t.rows) == 0 {
		return
	}
	var b strings.Builder
	if !r.listed {
		r.listed = true
		r.tableFormatter = newTableFormatter(t.rows)
		b.WriteString(r.header() + "\n")
		for _, row := range t.rows {
			b.WriteString(r.row(row, t.last) + "\n")
			r.printed[row] = printedCells{row.status, row.step}
		}
		r.finished, _, _ = t.counts()
		b.WriteString(t.footer(t.last) + "\n")
		r.write(b.String())
		return
	}
	for _, row := range t.rows {
		if now := (printedCells{row.status, row.step}); now != r.printed[row] {
			r.printed[row] = now
			b.WriteString(r.entry(row, t.last) + "\n")
		}
	}
	finished, _, _ := t.counts()
	if finished > r.finished || (t.draining && !r.draining) {
		b.WriteString(t.footer(t.last) + "\n")
	}
	r.finished, r.draining = finished, t.draining
	r.write(b.String())
}

func (r *appendingTableRenderer) write(s string) {
	if s == "" {
		return
	}
	if _, err := io.WriteString(r.out, s); err != nil {
		r.err = fmt.Errorf("write progress: %w", err)
	}
}

// Close returns the first error of writing.
func (r *appendingTableRenderer) Close() error {
	return r.err
}
