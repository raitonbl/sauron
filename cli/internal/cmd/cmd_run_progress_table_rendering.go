package cmd

import (
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"golang.org/x/text/width"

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
		f.widths[i] = columns(tableHeaders[i])
	}
	f.widths[columnStatus] = len(statusUndefined)
	for _, r := range rows {
		for i, cell := range r.cells(r.steps) {
			f.widths[i] = max(f.widths[i], columns(cell))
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
		r.scenario.Location(),
		group,
		r.status,
		fmt.Sprintf("%d/%d", step, r.steps),
	}
}

func (f tableFormatter) line(cells [len(tableHeaders) - 1]string, age string) string {
	var b strings.Builder
	for i, cell := range cells {
		b.WriteString(cell)
		b.WriteString(strings.Repeat(" ", max(f.widths[i]-columns(cell), 0)))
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
// its cleanup. A scenario with no error has none.
func (tableFormatter) errorBlock(r *progressRow) string {
	if r.result.Err == nil || (r.outcome != service.OutcomeFailed && r.outcome != service.OutcomeErrored) {
		return ""
	}
	msg := strings.ReplaceAll(r.result.Err.Error(), "\n", "\n"+strings.Repeat(" ", errorIndent))
	switch {
	case r.result.SetupFailed():
		return "  Setup:    " + msg
	case r.result.CleanupFailed():
		return "  Cleanup:  " + msg
	}
	text := service.PlannedScenario{Scenario: r.scenario, Keywords: r.keywords}.StepText(r.step - 1)
	return fmt.Sprintf("  Step %d/%d: %s\n  Error:    %s", r.step, r.steps, text, msg)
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

// columns is how many columns of a terminal s takes.
func columns(s string) int {
	n := 0
	for _, r := range s {
		n += runeColumns(r)
	}
	return n
}

// runeColumns is 2 for an East Asian wide or fullwidth rune, which most emoji are, else 1.
func runeColumns(r rune) int {
	switch width.LookupRune(r).Kind() {
	case width.EastAsianWide, width.EastAsianFullwidth:
		return 2
	}
	return 1
}

// silence is the longest the appending renderer goes without writing: the footer then says the
// run is still alive.
const silence = time.Minute

// appendingTableRenderer writes the table as a log, with no cursor codes: every row once, then
// one more whenever its status changes, and the footer after each finished row and after each
// minute with nothing written.
type appendingTableRenderer struct {
	tableFormatter
	out io.Writer

	mu sync.Mutex
	// table is a copy of the table last drawn: the ticker writes its footer while the monitor
	// folds the next event into the original.
	table      *progressTable
	printed    map[*progressRow]string
	finished   int
	draining   bool
	written    time.Time
	stopTicker chan struct{}
	tickerDone chan struct{}
	closed     bool
	err        error
}

func newAppendingTableRenderer(out io.Writer) *appendingTableRenderer {
	return &appendingTableRenderer{out: out, printed: map[*progressRow]string{}}
}

// draw starts the ticker with the first frame, so a renderer of a run that never starts leaves
// no goroutine.
func (r *appendingTableRenderer) draw(t *progressTable) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || r.err != nil || len(t.rows) == 0 {
		return
	}
	first := r.table == nil
	r.table = snapshot(t)
	var b strings.Builder
	if first {
		r.tableFormatter = newTableFormatter(t.rows)
		_, _ = b.WriteString(r.header() + "\n")
	}
	for _, row := range t.rows {
		if row.status != r.printed[row] {
			r.printed[row] = row.status
			_, _ = b.WriteString(r.entry(row, t.last) + "\n")
		}
	}
	finished, _, _ := t.counts()
	if first || finished > r.finished || (t.draining && !r.draining) {
		_, _ = b.WriteString(t.footer(t.last) + "\n")
	}
	r.finished, r.draining = finished, t.draining
	r.write(b.String())
	if first {
		r.stopTicker, r.tickerDone = make(chan struct{}), make(chan struct{})
		go r.tick(r.stopTicker, r.tickerDone)
	}
}

func (r *appendingTableRenderer) tick(stop <-chan struct{}, done chan<- struct{}) {
	defer close(done)
	timer := time.NewTimer(silence)
	defer timer.Stop()
	for {
		select {
		case <-stop:
			return
		case <-timer.C:
			r.mu.Lock()
			if r.err == nil && time.Since(r.written) >= silence {
				r.write(r.table.footer(time.Now()) + "\n")
			}
			// After a failed write nothing is written again, so the timer would re-arm at once.
			if r.err != nil {
				r.mu.Unlock()
				return
			}
			timer.Reset(time.Until(r.written.Add(silence)))
			r.mu.Unlock()
		}
	}
}

func (r *appendingTableRenderer) write(s string) {
	if s == "" {
		return
	}
	r.written = time.Now()
	if _, err := io.WriteString(r.out, s); err != nil {
		r.err = fmt.Errorf("write progress: %w", err)
	}
}

// Close stops the ticker, then returns the first error of writing.
func (r *appendingTableRenderer) Close() error {
	r.mu.Lock()
	stop, done := r.stopTicker, r.tickerDone
	r.closed, r.stopTicker = true, nil
	r.mu.Unlock()
	if stop != nil {
		close(stop)
		<-done
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.err
}

// ageWidth is the widest AGE a narrow terminal keeps room for (59m59s).
const ageWidth = 6

// liveTableRenderer draws the table in place on a terminal. The header, the rows still to finish
// and the footer are a region at the bottom, erased and drawn again on each event, each second and
// around each log line; a finished row leaves it for the scrollback, with its error block.
type liveTableRenderer struct {
	tableFormatter
	out  io.Writer
	size func() (width, height int)

	mu sync.Mutex
	// table is a copy of the table last drawn: the ticker draws it while the monitor folds the
	// next event into the original.
	table       *progressTable
	scrolled    map[string]bool
	regionLines int
	stopTicker  chan struct{}
	tickerDone  chan struct{}
	closed      bool
	err         error
}

func newLiveTableRenderer(out io.Writer, size func() (width, height int)) *liveTableRenderer {
	return &liveTableRenderer{out: out, size: size, scrolled: map[string]bool{}}
}

// draw starts the ticker with the first frame, so a renderer of a run that never starts leaves
// no goroutine.
func (r *liveTableRenderer) draw(t *progressTable) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || len(t.rows) == 0 {
		return
	}
	first := r.table == nil
	r.table = snapshot(t)
	if first {
		r.tableFormatter = newTableFormatter(r.table.rows)
		r.stopTicker, r.tickerDone = make(chan struct{}), make(chan struct{})
		go r.tick(r.stopTicker, r.tickerDone)
	}
	r.frame(t.last)
}

func (r *liveTableRenderer) tick(stop <-chan struct{}, done chan<- struct{}) {
	defer close(done)
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			r.mu.Lock()
			if !r.closed {
				r.frame(time.Now())
			}
			r.mu.Unlock()
		}
	}
}

// frame erases the region, writes the rows finished since the last frame to the scrollback,
// then draws the region again. Each line of the region is cut at the
// terminal's width, since the erasure counts one line per line drawn; a line of the scrollback may wrap.
func (r *liveTableRenderer) frame(now time.Time) {
	width, height := r.size()
	f := r.fitted(width)
	var scrollback []string
	for _, row := range r.table.rows {
		if row.finished() && !r.scrolled[row.scenario.Location()] {
			r.scrolled[row.scenario.Location()] = true
			line := fittedRow(f, row, now)
			if block := f.errorBlock(row); block != "" {
				line += "\n" + block
			}
			scrollback = append(scrollback, line)
		}
	}
	region := r.region(f, height, now)
	var b strings.Builder
	b.WriteString(r.erasure())
	for _, block := range scrollback {
		_, _ = b.WriteString(block + "\n")
	}
	for _, line := range region {
		_, _ = b.WriteString(cut(line, width) + "\n")
	}
	r.regionLines = len(region)
	r.write(b.String())
}

// region is the header, the rows still to finish, running and waiting ones first, and the
// footer, in at most height-1 lines. What does not fit gives way in order: pending rows, running
// rows, then the header; a line counts the hidden rows, and neither it nor the footer gives way.
func (r *liveTableRenderer) region(f tableFormatter, height int, now time.Time) []string {
	var active, pending []*progressRow
	for _, row := range r.table.rows {
		switch {
		case row.finished():
		case row.status == statusPending:
			pending = append(pending, row)
		default:
			active = append(active, row)
		}
	}
	unfinished := append(active, pending...)
	room := height - 2
	lines := []string{f.header()}
	shown := unfinished
	if 1+len(unfinished) > room {
		shown = unfinished[:max(room-2, 0)]
		if room < 2 {
			lines = nil
		}
	}
	for _, row := range shown {
		lines = append(lines, fittedRow(f, row, now))
	}
	if hidden := unfinished[len(shown):]; len(hidden) > 0 && room > 0 {
		lines = append(lines, hiddenCount(hidden))
	}
	return append(lines, r.table.footer(now))
}

// hiddenCount counts the rows a short terminal hides, Running and the others as the footer does,
// leaving out a count of zero.
func hiddenCount(hidden []*progressRow) string {
	running := 0
	for _, row := range hidden {
		if row.status == statusRunning {
			running++
		}
	}
	var parts []string
	if running > 0 {
		parts = append(parts, fmt.Sprintf("%d running", running))
	}
	if pending := len(hidden) - running; pending > 0 {
		parts = append(parts, fmt.Sprintf("%d pending", pending))
	}
	return "... " + strings.Join(parts, ", ") + " hidden"
}

// fitted is the formatter for a terminal's width: NAME gives up what the columns and the widest
// AGE lack, down to its header's width.
func (r *liveTableRenderer) fitted(width int) tableFormatter {
	f := r.tableFormatter
	lack := ageWidth - width
	for _, w := range f.widths {
		lack += w
	}
	if lack > 0 {
		f.widths[0] = max(columns(tableHeaders[0])+columnPadding, f.widths[0]-lack)
	}
	return f
}

// fittedRow is the row with its name cut to f's NAME column, ending in "…".
func fittedRow(f tableFormatter, row *progressRow, now time.Time) string {
	cells := row.cells(row.step)
	if room := f.widths[0] - columnPadding; columns(cells[0]) > room {
		cells[0] = cut(cells[0], room-1) + "…"
	}
	return f.line(cells, row.age(now))
}

// Write writes a log line above the region: it erases the region, writes the line and draws the
// region again. Before the first frame and after Close, the line is written as it is.
func (r *liveTableRenderer) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	drawn := !r.closed && r.table != nil
	line := string(p)
	if drawn {
		line = r.erasure() + line
	}
	if _, err := io.WriteString(r.out, line); err != nil {
		return 0, fmt.Errorf("write log: %w", err)
	}
	if drawn {
		r.regionLines = 0
		r.frame(time.Now())
	}
	return len(p), nil
}

// Close erases the region and stops the ticker, then returns the first error of writing.
func (r *liveTableRenderer) Close() error {
	r.mu.Lock()
	stop, done := r.stopTicker, r.tickerDone
	if !r.closed {
		r.write(r.erasure())
	}
	r.closed, r.stopTicker = true, nil
	err := r.err
	r.mu.Unlock()
	if stop != nil {
		close(stop)
		<-done
	}
	return err
}

// erasure moves the cursor to the region's first line and erases down to the screen's end.
func (r *liveTableRenderer) erasure() string {
	if r.regionLines == 0 {
		return ""
	}
	return fmt.Sprintf("\x1b[%dA\x1b[J", r.regionLines)
}

func (r *liveTableRenderer) write(s string) {
	if r.err != nil || s == "" {
		return
	}
	if _, err := io.WriteString(r.out, s); err != nil {
		r.err = fmt.Errorf("write progress: %w", err)
	}
}

// snapshot copies what a frame reads of a table.
func snapshot(t *progressTable) *progressTable {
	c := &progressTable{rows: make([]*progressRow, len(t.rows)), start: t.start, last: t.last, draining: t.draining}
	for i, row := range t.rows {
		copied := *row
		c.rows[i] = &copied
	}
	return c
}

// cut cuts a line at a width in columns, with no ellipsis.
func cut(line string, width int) string {
	n := 0
	for i, r := range line {
		if n += runeColumns(r); n > width {
			return line[:i]
		}
	}
	return line
}
