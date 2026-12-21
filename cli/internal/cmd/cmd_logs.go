package cmd

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/cmd/client"
	"github.com/raitonbl/sauron/cli/internal/cmd/components"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
)

func newLogsCmd(build config.BuildInfo) *cobra.Command {
	var (
		flags       readFlags
		project, ex string
		tests       []string
		selected    string
		tail        int
		follow      bool
	)
	c := &cobra.Command{
		Use:   "logs",
		Short: "Print the log of an execution's scenarios, and with -f follow it as it runs",
		Long: "Print the log lines of an execution's scenarios, oldest first, each with its time. With more than one scenario, " +
			"a line ==> <file>: <scenario> <== comes before each one's lines. -t and -l narrow the scenarios, --tail keeps the " +
			"last lines of each.\n\n" +
			"With -f it then follows the execution: each scenario that starts or ends prints a line, and each new log line " +
			"prints as it comes, until the execution ends; Ctrl+C stops following and leaves the execution running.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			sel, err := parseSelector(selected, "group", "tag", "status", "feature")
			if err != nil {
				return err
			}
			if tail < -1 {
				return errors.New("--tail must be at least 0")
			}
			return flags.run(c, build, []components.Format{components.FormatTable}, func(ctx context.Context, r *reader) error {
				e, err := r.execution(ctx, project, ex)
				if err != nil {
					return err
				}
				l := &logPrinter{reader: r, execution: e.Value.ID, tail: tail, offsets: map[string]int{}, states: map[string]string{}}
				l.keep = func(s client.Scenario, path string) bool {
					return testFilter(tests).matches(path, s.Name) &&
						sel.matches("group", cmp.Or(s.ExecutionGroup, components.None)) &&
						sel.matches("tag", tagValues(s.Tag)...) &&
						sel.matchesState("status", s.State) &&
						sel.matches("feature", path)
				}
				if !follow {
					return l.print(ctx)
				}
				return l.follow(ctx)
			})
		},
	}
	flags.bind(c, build, components.FormatTable)
	bindProject(c, &project)
	bindExecution(c, &ex)
	_ = c.MarkFlagRequired("execution")
	bindTests(c, &tests)
	bindSelector(c, &selected, "group=, tag=, status=, feature=")
	c.Flags().IntVar(&tail, "tail", -1, "print only the last lines of each scenario's log (default: all)")
	c.Flags().BoolVarP(&follow, "follow", "f", false, "follow the execution until it ends: scenarios that start and end, and new log lines")
	return c
}

// Prints the log of the scenarios of one execution that keep selects, and remembers what it printed of each, so a
// follow prints only what is new.
type logPrinter struct {
	*reader
	execution string
	tail      int
	keep      func(s client.Scenario, path string) bool
	// What was printed of each scenario's log, by id, and the state each was last seen in.
	offsets map[string]int
	states  map[string]string
	// The scenario whose lines were printed last: a header comes before another's.
	current string
	many    bool
}

type logScenario struct {
	client.Scenario
	path string
}

// The scenarios of the execution keep selects, in their groups' order; none is a failure.
func (l *logPrinter) scenarios(ctx context.Context) ([]logScenario, error) {
	features, err := l.client.Features(ctx, l.execution)
	if err != nil {
		return nil, err
	}
	items, err := l.client.Scenarios(ctx, l.execution)
	if err != nil {
		return nil, err
	}
	var out []logScenario
	for _, row := range scenarioRows(items, features) {
		if l.keep(row.item.Value, row.feature.Path) {
			out = append(out, logScenario{Scenario: row.item.Value, path: row.feature.Path})
		}
	}
	if len(out) == 0 {
		return nil, asFailure(errors.New("no scenario of the execution matches -t and -l"))
	}
	l.many = len(out) > 1
	return out, nil
}

func (l *logPrinter) print(ctx context.Context) error {
	scenarios, err := l.scenarios(ctx)
	if err != nil {
		return err
	}
	for _, s := range scenarios {
		l.states[s.ID] = s.State
		if err := l.lines(ctx, s, true); err != nil {
			return err
		}
	}
	return nil
}

// Prints what the log has, then follows the execution until it ends or ctx does: a signal stops the following and
// leaves the execution as it is.
func (l *logPrinter) follow(ctx context.Context) error {
	changes, err := l.client.Changes(ctx, l.execution)
	if err != nil {
		return err
	}
	if err := l.print(ctx); err != nil {
		return err
	}
	poll := time.NewTicker(followPoll)
	defer poll.Stop()
	for {
		finished, err := l.next(ctx)
		if err != nil || finished {
			return err
		}
		// A stream that ends leaves the poll.
		if closed, err := nextChange(ctx, "follow", changes, poll.C); err != nil {
			return err
		} else if closed {
			changes = nil
		}
	}
}

// Prints what changed of the selected scenarios since the last read, and says whether the execution has ended.
func (l *logPrinter) next(ctx context.Context) (bool, error) {
	e, err := l.client.Execution(ctx, l.execution)
	if err != nil {
		return false, err
	}
	scenarios, err := l.scenarios(ctx)
	if err != nil {
		return false, err
	}
	for _, s := range scenarios {
		if err := l.changed(ctx, s); err != nil {
			return false, err
		}
	}
	return model.ExecutionState(e.Value.State).Finished(), nil
}

// A scenario that started prints a line, then its new log lines; one that ended, its new lines, then a line.
func (l *logPrinter) changed(ctx context.Context, s logScenario) error {
	was := l.states[s.ID]
	l.states[s.ID] = s.State
	if was == s.State && s.State != string(model.StateRunning) {
		return nil
	}
	if was == string(model.StatePending) || was == "" {
		if s.StartDate != nil {
			if err := l.event(*s.StartDate, s, "started"); err != nil {
				return err
			}
		}
	}
	if err := l.lines(ctx, s, false); err != nil {
		return err
	}
	if model.State(s.State).Finished() && s.State != was {
		return l.event(cmp.Or(timeOf(s.CompletionDate), l.now), s, strings.ToLower(components.StatusWord(s.State)))
	}
	return nil
}

// Prints the lines of s's log not yet printed; first, with --tail, only the last of them.
func (l *logPrinter) lines(ctx context.Context, s logScenario, first bool) error {
	if s.State == string(model.StatePending) {
		return nil
	}
	lines, total, err := l.client.Log(ctx, l.execution, s.ID, l.offsets[s.ID])
	if err != nil {
		return err
	}
	l.offsets[s.ID] = total
	if first && l.tail >= 0 && len(lines) > l.tail {
		lines = lines[len(lines)-l.tail:]
	}
	if len(lines) == 0 {
		return nil
	}
	if l.many && l.current != s.ID {
		if err := l.write(fmt.Sprintf("==> %s: %s <==\n", s.path, s.Name)); err != nil {
			return err
		}
	}
	l.current = s.ID
	for _, line := range lines {
		if err := l.write(fmt.Sprintf("%s  %s\n", clock(line.Time), line.Message)); err != nil {
			return err
		}
	}
	return nil
}

// 14:06:02  [release]  started  "Release notes are generated"
func (l *logPrinter) event(at time.Time, s logScenario, what string) error {
	l.current = ""
	return l.write(fmt.Sprintf("%s  [%s]  %-9s %q\n", clock(at), cmp.Or(s.ExecutionGroup, components.None), what, s.Name))
}

func (l *logPrinter) write(s string) error {
	if _, err := io.WriteString(l.out, s); err != nil {
		return asErrored(fmt.Errorf("print: %w", err))
	}
	return nil
}

func clock(t time.Time) string {
	return t.Local().Format(time.TimeOnly)
}

func timeOf(t *time.Time) time.Time {
	if t == nil {
		return time.Time{}
	}
	return *t
}
