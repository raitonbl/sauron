package cmd

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/delfimarime/sauron/cli/internal/service"
)

// The columns, AGE last and never padded.
var tableHeaders = [...]string{"NAME", "FEATURE", "GROUP", "STATUS", "STEP", "AGE"}

const (
	columnStatus  = 3
	columnPadding = 3
	// errorIndent is the width of "  Error:    ": a multi-line error continues under its first line.
	errorIndent = 12
)

// tableColumnWidths are the widths of the columns before AGE: the longest cell, the header
// included, plus the padding. STATUS is as wide as its longest label.
type tableColumnWidths [len(tableHeaders) - 1]int

// tableFormatter renders rows with the widths it was built with, so rows line up across draws.
type tableFormatter struct {
	widths tableColumnWidths
}

func newTableFormatter(rows []*progressRow) tableFormatter {
	var f tableFormatter
	for i := range f.widths {
		f.widths[i] = utf8.RuneCountInString(tableHeaders[i])
	}
	f.widths[columnStatus] = len(statusUndefined)
	for _, r := range rows {
		for i, cell := range r.cells(r.steps) {
			f.widths[i] = max(f.widths[i], utf8.RuneCountInString(cell))
		}
	}
	for i := range f.widths {
		f.widths[i] += columnPadding
	}
	return f
}

func (r *progressRow) cells(step int) [len(tableHeaders) - 1]string {
	group := r.group
	if group == "" {
		group = "<none>"
	}
	return [...]string{
		r.scenario.Name,
		fmt.Sprintf("%s:%d", r.scenario.Source.Path, r.scenario.Line()),
		group,
		r.status,
		fmt.Sprintf("%d/%d", step, r.steps),
	}
}

func (f tableFormatter) line(cells [len(tableHeaders) - 1]string, age string) string {
	var b strings.Builder
	for i, cell := range cells {
		fmt.Fprintf(&b, "%-*s", f.widths[i], cell)
	}
	b.WriteString(age)
	return b.String()
}

func (f tableFormatter) header() string {
	var cells [len(tableHeaders) - 1]string
	copy(cells[:], tableHeaders[:])
	return f.line(cells, tableHeaders[len(tableHeaders)-1])
}

func (f tableFormatter) row(r *progressRow, now time.Time) string {
	return f.line(r.cells(r.step), r.age(now))
}

// entry is a row with its error block, if it has one.
func (f tableFormatter) entry(r *progressRow, now time.Time) string {
	if block := f.errorBlock(r); block != "" {
		return f.row(r, now) + "\n" + block
	}
	return f.row(r, now)
}

func (r *progressRow) age(now time.Time) string {
	switch {
	case r.finished() && r.started:
		return formatAge(r.duration)
	case r.finished(), r.status == statusPending:
		return "-"
	default:
		return formatAge(now.Sub(r.since))
	}
}

// errorBlock says where a failed or errored scenario stopped and why: its setup, a step, or
// its cleanup when its last step passed. A scenario with no error has none.
func (tableFormatter) errorBlock(r *progressRow) string {
	if r.err == nil || (r.outcome != service.OutcomeFailed && r.outcome != service.OutcomeErrored) {
		return ""
	}
	msg := strings.ReplaceAll(r.err.Error(), "\n", "\n"+strings.Repeat(" ", errorIndent))
	switch {
	case r.step == 0:
		return "  Setup:    " + msg
	case r.step == r.steps && r.stepStatus == service.StepStatusPassed:
		return "  Cleanup:  " + msg
	}
	return fmt.Sprintf("  Step %d/%d: %s\n  Error:    %s", r.step, r.steps, r.stepText(r.step-1), msg)
}

// stepText is the step at index with its keyword, as written.
func (r *progressRow) stepText(index int) string {
	if index >= len(r.scenario.Steps) {
		return ""
	}
	text := r.scenario.Steps[index].Text
	if index < len(r.keywords) && r.keywords[index] != "" {
		text = r.keywords[index] + " " + text
	}
	return text
}

// formatAge is a duration without its zero units (41s, 6m19s, 12m, 1h4m), "-" when negative.
func formatAge(d time.Duration) string {
	if d < 0 {
		return "-"
	}
	d = d.Truncate(time.Second)
	h, m, s := int(d.Hours()), int(d.Minutes())%60, int(d.Seconds())%60
	switch {
	case h > 0 && m > 0:
		return fmt.Sprintf("%dh%dm", h, m)
	case h > 0:
		return fmt.Sprintf("%dh", h)
	case m > 0 && s > 0:
		return fmt.Sprintf("%dm%ds", m, s)
	case m > 0:
		return fmt.Sprintf("%dm", m)
	}
	return fmt.Sprintf("%ds", s)
}

// formatElapsed is a run's time with fixed-width units (48s, 12m04s, 1h04m12s).
func formatElapsed(d time.Duration) string {
	d = max(d, 0).Truncate(time.Second)
	h, m, s := int(d.Hours()), int(d.Minutes())%60, int(d.Seconds())%60
	switch {
	case h > 0:
		return fmt.Sprintf("%dh%02dm%02ds", h, m, s)
	case m > 0:
		return fmt.Sprintf("%dm%02ds", m, s)
	}
	return fmt.Sprintf("%ds", s)
}
