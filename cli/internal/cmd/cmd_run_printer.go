package cmd

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/raitonbl/sauron/cli/internal/cmd/client"
	"github.com/raitonbl/sauron/cli/internal/cmd/components"
)

// Prints a run as the terminal shows it: a line that says what runs, then one line per group, redrawn in place on a
// terminal, or with -v a line per scenario as it ends; when it ends, one result row per group, the failures, the
// result line and where the report is. -q prints nothing. Every line passes through mask.
type runPrinter struct {
	out     io.Writer
	style   components.Style
	mask    func(string) string
	verbose bool
	// Redraws the group table in place: the output is a terminal.
	live  bool
	now   func() time.Time
	err   error
	head  bool
	// What the header says before the count, as "same scope and parameters as X, ".
	note string
	drawn int
	shown map[string]bool
	width [2]int
}

func newRunPrinter(out io.Writer, style components.Style, verbose bool, mask func(string) string) *runPrinter {
	if mask == nil {
		mask = func(s string) string { return s }
	}
	return &runPrinter{out: out, style: style, mask: mask, verbose: verbose, live: !verbose && isTerminal(out), now: time.Now, shown: map[string]bool{}}
}

// A terminal, not a file, a pipe or the null device.
func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	if err != nil || info.Mode()&os.ModeCharDevice == 0 {
		return false
	}
	null, err := os.Stat(os.DevNull)
	return err != nil || !os.SameFile(info, null)
}

func (p *runPrinter) write(s string) {
	if p.err != nil || s == "" {
		return
	}
	if _, err := io.WriteString(p.out, p.mask(s)); err != nil {
		p.err = fmt.Errorf("print: %w", err)
	}
}

// What runs, once the scenarios are known.
func (p *runPrinter) header(e client.Execution, items []client.Item[client.Scenario]) {
	if p.head || len(items) == 0 {
		return
	}
	p.head = true
	groups := groupsOf(items)
	p.write(fmt.Sprintf("%s: %s%s in %s\n", e.Name, p.note, plural(len(items), "scenario"), plural(len(groups), "group")))
	for _, item := range items {
		p.width[0] = max(p.width[0], len("NAME"), len(item.Value.Name))
		p.width[1] = max(p.width[1], len("GROUP"), len(cellOf(item.Value.ExecutionGroup)))
	}
	if p.verbose {
		p.write(p.scenarioRow("NAME", "GROUP", "STATUS", "DURATION"))
	}
}

// The execution as it is now.
func (p *runPrinter) update(e client.Execution, items []client.Item[client.Scenario]) {
	p.header(e, items)
	if p.verbose {
		p.ended(items)
		return
	}
	if p.live {
		p.redraw(groupsTable(groupsOf(items), p.style))
	}
}

// With -v, a row for each scenario that ended since the last update.
func (p *runPrinter) ended(items []client.Item[client.Scenario]) {
	for _, item := range items {
		s := item.Value
		if s.CompletionDate == nil || p.shown[s.ID] {
			continue
		}
		p.shown[s.ID] = true
		p.write(p.scenarioRow(s.Name, cellOf(s.ExecutionGroup), p.style.Word(s.State), components.Elapsed(s.StartDate, s.CompletionDate, p.now())))
	}
}

func (p *runPrinter) scenarioRow(name, group, status, duration string) string {
	return fmt.Sprintf("%-*s   %-*s   %s   %s\n", p.width[0], name, p.width[1], group, status, duration)
}

// Replaces the table last drawn with t.
func (p *runPrinter) redraw(t components.Table) {
	var buf bytes.Buffer
	if err := t.Write(&buf, false); err != nil {
		p.err = err
		return
	}
	p.clear()
	p.write(buf.String())
	p.drawn = strings.Count(buf.String(), "\n")
}

func (p *runPrinter) clear() {
	if p.drawn > 0 {
		p.write(fmt.Sprintf("\x1b[%dA\x1b[J", p.drawn))
		p.drawn = 0
	}
}

// The first signal asked the execution to stop.
func (p *runPrinter) stopping(items []client.Item[client.Scenario]) {
	p.clear()
	running, waiting := 0, 0
	for _, item := range items {
		switch item.Value.State {
		case "RUNNING":
			running++
		case "PENDING":
			waiting++
		}
	}
	p.write(fmt.Sprintf("Stopping: %s stopped, %d did not start.\n", plural(running, "running scenario"), waiting))
}

// How the execution ended, then report, the line that says where the report is.
func (p *runPrinter) final(e client.Execution, items []client.Item[client.Scenario], report string) error {
	p.header(e, items)
	if p.verbose {
		p.ended(items)
	}
	p.clear()
	groups := groupsOf(items)
	if len(groups) > 0 {
		p.table(resultsTable(groups, p.style, p.now()))
	}
	if failures := failuresTable(items); len(failures.Rows) > 0 {
		p.table(failures)
	}
	p.write(p.resultLine(e, items) + "\n")
	p.write(report)
	return p.err
}

func (p *runPrinter) table(t components.Table) {
	var buf bytes.Buffer
	if err := t.Write(&buf, false); err != nil && p.err == nil {
		p.err = err
	}
	p.write(buf.String())
}

// "✓ PASSED    9 passed in 19m20s", or the execution's error when it errored before a scenario ran.
func (p *runPrinter) resultLine(e client.Execution, items []client.Item[client.Scenario]) string {
	took := components.Elapsed(e.StartDate, e.CompletionDate, p.now())
	if len(items) == 0 && e.Error != "" {
		return p.style.Status(e.State) + "    " + e.Error
	}
	counts := map[string]int{}
	for _, item := range items {
		counts[item.Value.State]++
	}
	summary := strconv.Itoa(counts["PASSED"]) + " passed"
	if counts["PASSED"] != len(items) || e.State != "COMPLETE" {
		summary += ", " + strconv.Itoa(counts["FAILED"]) + " failed"
		if counts["ERRORED"] > 0 {
			summary += ", " + strconv.Itoa(counts["ERRORED"]) + " errored"
		}
	}
	return p.style.Status(e.State) + "    " + summary + " in " + took
}

// One row per group: its mode, how it ended, its counts and how long it took.
func resultsTable(groups []group, style components.Style, now time.Time) components.Table {
	t := components.Table{Columns: []components.Column{
		{Header: "name"}, {Header: "mode"}, {Header: "status"}, {Header: "passed"}, {Header: "failed"}, {Header: "duration"},
	}}
	for _, g := range groups {
		var passed, failed int
		var start, end *time.Time
		for _, s := range g.scenarios {
			switch s.State {
			case "PASSED":
				passed++
			case "FAILED", "ERRORED":
				failed++
			}
			start, end = earliest(start, s.StartDate), latest(end, s.CompletionDate)
		}
		t.Rows = append(t.Rows, []string{g.name, modeOf(g), style.Word(g.state), strconv.Itoa(passed), strconv.Itoa(failed), components.Elapsed(start, end, now)})
	}
	return t
}

// One row per scenario that failed or errored: its group, the step it failed on and why.
func failuresTable(items []client.Item[client.Scenario]) components.Table {
	t := components.Table{Columns: []components.Column{{Header: "name"}, {Header: "group"}, {Header: "step"}, {Header: "reason"}}}
	for _, item := range items {
		s := item.Value
		if s.State != "FAILED" && s.State != "ERRORED" {
			continue
		}
		step, reason := failedStep(s)
		reason, _, _ = strings.Cut(reason, "\n")
		t.Rows = append(t.Rows, []string{s.Name, s.ExecutionGroup, step, reason})
	}
	return t
}

func modeOf(g group) string {
	if g.name == "" {
		return "pool"
	}
	return "queue"
}

func earliest(a, b *time.Time) *time.Time {
	if a == nil || (b != nil && b.Before(*a)) {
		return b
	}
	return a
}

func latest(a, b *time.Time) *time.Time {
	if a == nil || (b != nil && b.After(*a)) {
		return b
	}
	return a
}

func cellOf(s string) string {
	if s == "" {
		return "<none>"
	}
	return s
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return strconv.Itoa(n) + " " + word + "s"
}


// The step that did not pass, counted from 1, and why on one line: its own error, else the scenario's. A scenario read without its
// steps names the step it was on.
func failedStep(s client.Scenario) (step, reason string) {
	for _, st := range s.Step {
		if st.State == "FAILED" || st.State == "ERRORED" {
			st.Error, _, _ = strings.Cut(st.Error, "\n")
			return strconv.Itoa(st.Index + 1), stepError(st)
		}
	}
	reason = s.Error
	if reason == "" {
		reason = s.Reason
	}
	if s.CurrentStep != nil {
		return strconv.Itoa(s.CurrentStep.Index + 1), reason
	}
	return "", reason
}
