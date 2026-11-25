package execution

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	messages "github.com/cucumber/messages/go/v34"
	"go.yaml.in/yaml/v3"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/service"
)

const reportAPIVersion = "sauron.delfimarime.github.io/v1alpha1"

// reportDirectoryWriter is the monitor that writes the run's report as its events arrive: the
// run's overview.yaml, and each scenario's overview.yaml and bdd.txt, rewritten whole on each
// event that changes them. A file that cannot be written fails the run, never a scenario:
// the first error is kept for Close, and the writing goes on.
type reportDirectoryWriter struct {
	dirs      scenarioDirectories
	files     scenarioTelemetryFileOpener
	scenarios *scenarioRecords
	// run is the run's overview but its totals, scenarios and verdict, which are read from scenarios.
	run runReport
	err error
}

// newReportDirectoryWriter makes dir, with its parents, or takes it when it is empty: a run
// never mixes its report with another's.
func newReportDirectoryWriter(dir string, planned []service.PlannedScenario, build config.BuildInfo, cfg config.Configuration, router telemetryFileRouter) (*reportDirectoryWriter, error) {
	entries, err := os.ReadDir(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return nil, fmt.Errorf("execution: report: %w", err)
	case len(entries) > 0:
		return nil, fmt.Errorf("execution: report: %s is not empty: %w", dir, fs.ErrExist)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("execution: report: %w", err)
	}
	plugins := make([]runReportPlugin, 0, len(cfg.Plugins))
	for name, p := range cfg.Plugins {
		plugins = append(plugins, runReportPlugin{Name: name, File: p.File})
	}
	slices.SortFunc(plugins, func(a, b runReportPlugin) int { return strings.Compare(a.Name, b.Name) })
	dirs := newScenarioDirectories(dir, planned)
	return &reportDirectoryWriter{
		dirs:      dirs,
		files:     scenarioTelemetryFileOpener{router: router, dirs: dirs, open: map[string]string{}},
		scenarios: newScenarioRecords(planned),
		run: runReport{
			APIVersion:    reportAPIVersion,
			Kind:          "RunReport",
			Metadata:      runReportMetadata{CLI: runReportCLI{Version: build.Version, Hash: build.Hash}},
			Status:        "running",
			Configuration: cfg.Public(),
			Plugins:       plugins,
		},
	}, nil
}

// Notify gives RunFinished the first error of a write, so the run's overview fails the run as
// Close does. Every scenario's files are written from the run's start on.
func (w *reportDirectoryWriter) Notify(e service.Event) {
	if finished, ok := e.(service.RunFinished); ok && w.err != nil {
		finished.Err = errors.Join(finished.Err, w.err)
		e = finished
	}
	w.keep(w.files.notify(e))
	w.scenarios.record(e)
	w.keep(w.writeRunOverview(e))
	var changed []*scenarioRecord
	switch e.(type) {
	case service.RunStarted:
		changed = w.scenarios.written
	case service.ScenarioWaiting, service.ScenarioStarted, service.StepFinished, service.ScenarioFinished:
		if s := w.scenarios.of(e); s != nil {
			changed = []*scenarioRecord{s}
		}
	case service.ScenarioFactsChanged:
		if s := w.scenarios.of(e); s != nil {
			w.writeOverview(s)
		}
	}
	for _, s := range changed {
		w.writeOverview(s)
		w.keep(writeFile(filepath.Join(w.dirs.of(s.Scenario), "bdd.txt"), []byte(bddOf(s))))
	}
}

func (w *reportDirectoryWriter) writeOverview(s *scenarioRecord) {
	w.keep(writeYAML(filepath.Join(w.dirs.of(s.Scenario), "overview.yaml"), overviewOf(s)))
}

func (w *reportDirectoryWriter) keep(err error) {
	if err != nil && w.err == nil {
		w.err = fmt.Errorf("execution: report: %w", err)
	}
}

// Close gives the first error of a write.
func (w *reportDirectoryWriter) Close() error {
	return w.err
}

type telemetryFileRouter interface {
	Open(traceID, dir string) error
	Close(traceID string) error
}

// scenarioTelemetryFileOpener has the router open the run's telemetry files at the report's
// root once the run starts, which telemetry closes once it stops, and a scenario's in its
// folder while it runs. A scenario with no trace id has none.
type scenarioTelemetryFileOpener struct {
	router telemetryFileRouter
	dirs   scenarioDirectories
	// open is the trace id of each scenario whose files are open, by Location.
	open map[string]string
}

func (o scenarioTelemetryFileOpener) notify(e service.Event) error {
	switch e := e.(type) {
	case service.RunStarted:
		return o.router.Open("", o.dirs.root)
	case service.ScenarioStarted:
		if e.TraceID == "" {
			return nil
		}
		if err := o.router.Open(e.TraceID, o.dirs.of(e.Scenario)); err != nil {
			return err
		}
		o.open[e.Scenario.Location()] = e.TraceID
	case service.ScenarioFinished:
		location := e.Result.Scenario.Location()
		traceID, ok := o.open[location]
		if !ok {
			return nil
		}
		delete(o.open, location)
		return o.router.Close(traceID)
	}
	return nil
}

// scenarioRecords is what the report knows of each scenario, from its events.
type scenarioRecords struct {
	// written is every scenario, by feature file, in the order written.
	written    []*scenarioRecord
	byLocation map[string]*scenarioRecord
}

type scenarioRecord struct {
	service.PlannedScenario
	status     string
	waitingAt  time.Time
	startedAt  time.Time
	finishedAt time.Time
	traceID    string
	facts      service.ScenarioFacts
	steps      []stepRecord
	// result is nil until the scenario finished.
	result *service.ScenarioResult
}

type stepRecord struct {
	startedAt time.Time
	// status is zero until the step finished.
	status   service.StepStatus
	duration time.Duration
	err      error
}

func newScenarioRecords(planned []service.PlannedScenario) *scenarioRecords {
	r := &scenarioRecords{byLocation: map[string]*scenarioRecord{}}
	for _, p := range planned {
		s := &scenarioRecord{PlannedScenario: p, status: "pending", steps: make([]stepRecord, len(p.Scenario.Steps))}
		r.written = append(r.written, s)
		r.byLocation[p.Scenario.Location()] = s
	}
	return r
}

// of is the record of the scenario e is about, nil when it is about none of the run's.
func (r *scenarioRecords) of(e service.Event) *scenarioRecord {
	var s service.Scenario
	switch e := e.(type) {
	case service.ScenarioWaiting:
		s = e.Scenario
	case service.ScenarioStarted:
		s = e.Scenario
	case service.StepStarted:
		s = e.Scenario
	case service.StepFinished:
		s = e.Scenario
	case service.ScenarioFactsChanged:
		s = e.Scenario
	case service.ScenarioFinished:
		s = e.Result.Scenario
	default:
		return nil
	}
	return r.byLocation[s.Location()]
}

func (r *scenarioRecords) record(e service.Event) {
	s := r.of(e)
	if s == nil {
		return
	}
	switch e := e.(type) {
	case service.ScenarioWaiting:
		s.status, s.waitingAt = "waiting", e.At
	case service.ScenarioStarted:
		s.status, s.startedAt, s.traceID = "running", e.At, e.TraceID
	case service.StepStarted:
		if step := s.step(e.Index); step != nil {
			step.startedAt = e.At
		}
	case service.StepFinished:
		if step := s.step(e.Index); step != nil {
			step.status, step.duration, step.err = e.Status, e.At.Sub(step.startedAt), e.Err
		}
	case service.ScenarioFactsChanged:
		s.facts = e.Facts
	case service.ScenarioFinished:
		result := e.Result
		s.status, s.finishedAt, s.result = "finished", e.At, &result
	}
}

func (s *scenarioRecord) step(index int) *stepRecord {
	if index < 0 || index >= len(s.steps) {
		return nil
	}
	return &s.steps[index]
}

func (s *scenarioRecord) started() bool {
	return !s.startedAt.IsZero()
}

func (s *scenarioRecord) tags() []string {
	tags := make([]string, 0, len(s.Scenario.Tags))
	for _, t := range s.Scenario.Tags {
		tags = append(tags, t.Name)
	}
	return tags
}

// failed says whether the scenario finished failed or errored.
func (s *scenarioRecord) failed() bool {
	return s.result != nil && (s.result.Outcome == service.OutcomeFailed || s.result.Outcome == service.OutcomeErrored)
}

// outcome is its outcome and reason, "" until it finished.
func (s *scenarioRecord) outcome() (outcome, reason string) {
	if s.result == nil {
		return "", ""
	}
	return string(s.result.Outcome), string(s.result.Reason)
}

func errorText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// utc is t in UTC, the zero time left zero.
func utc(t time.Time) time.Time {
	if t.IsZero() {
		return t
	}
	return t.UTC()
}

type runReport struct {
	APIVersion    string               `yaml:"apiVersion"`
	Kind          string               `yaml:"kind"`
	Metadata      runReportMetadata    `yaml:"metadata"`
	Status        string               `yaml:"status"`
	Drained       bool                 `yaml:"drained"`
	Verdict       string               `yaml:"verdict,omitempty"`
	Error         string               `yaml:"error,omitempty"`
	StartedAt     time.Time            `yaml:"startedAt,omitempty"`
	DrainedAt     time.Time            `yaml:"drainedAt,omitempty"`
	FinishedAt    time.Time            `yaml:"finishedAt,omitempty"`
	Configuration map[string]any       `yaml:"configuration"`
	Plugins       []runReportPlugin    `yaml:"plugins,omitempty"`
	Totals        runReportTotals      `yaml:"totals"`
	Scenarios     []runReportScenarios `yaml:"scenarios"`
}

type runReportMetadata struct {
	ID  string       `yaml:"id"`
	CLI runReportCLI `yaml:"cli"`
}

type runReportCLI struct {
	Version string `yaml:"version"`
	Hash    string `yaml:"hash"`
}

type runReportPlugin struct {
	Name string `yaml:"name"`
	File string `yaml:"file"`
}

type runReportTotals struct {
	Scenarios int `yaml:"scenarios"`
	Passed    int `yaml:"passed"`
	Failed    int `yaml:"failed"`
	Errored   int `yaml:"errored"`
	Skipped   int `yaml:"skipped"`
}

type runReportScenarios struct {
	Name      string `yaml:"name"`
	Feature   string `yaml:"feature"`
	Group     string `yaml:"group,omitempty"`
	Directory string `yaml:"directory"`
	Outcome   string `yaml:"outcome,omitempty"`
	Reason    string `yaml:"reason,omitempty"`
}

// writeRunOverview writes <dir>/overview.yaml: the run, its configuration without a secret or
// a parameter, and an index of its scenarios. It reads status: running until the run
// finished, and only then has a verdict.
func (w *reportDirectoryWriter) writeRunOverview(e service.Event) error {
	switch e := e.(type) {
	case service.RunStarted:
		w.run.Metadata.ID, w.run.StartedAt = e.RunID, utc(e.At)
	case service.RunDraining:
		w.run.Drained, w.run.DrainedAt = true, utc(e.At)
	case service.ScenarioFinished:
	case service.RunFinished:
		w.run.Status, w.run.FinishedAt, w.run.Error = "finished", utc(e.At), errorText(e.Err)
	default:
		return nil
	}
	return writeYAML(filepath.Join(w.dirs.root, "overview.yaml"), w.runOverview())
}

func (w *reportDirectoryWriter) runOverview() runReport {
	report := w.run
	report.Totals = runReportTotals{Scenarios: len(w.scenarios.written)}
	report.Scenarios = make([]runReportScenarios, 0, len(w.scenarios.written))
	passed := report.Error == ""
	for _, s := range w.scenarios.written {
		outcome, reason := s.outcome()
		report.Scenarios = append(report.Scenarios, runReportScenarios{
			Name: s.Scenario.Name, Feature: s.Scenario.Location(), Group: s.Group, Directory: w.dirs.relativeOf(s.Scenario), Outcome: outcome, Reason: reason,
		})
		passed = passed && s.result != nil && s.result.Outcome == service.OutcomePassed
		if s.result == nil {
			continue
		}
		switch s.result.Outcome {
		case service.OutcomePassed:
			report.Totals.Passed++
		case service.OutcomeFailed:
			report.Totals.Failed++
		case service.OutcomeErrored:
			report.Totals.Errored++
		case service.OutcomeSkipped:
			report.Totals.Skipped++
		}
	}
	switch {
	case report.Status != "finished":
	case passed:
		report.Verdict = "passed"
	default:
		report.Verdict = "failed"
	}
	return report
}

type scenarioReport struct {
	APIVersion   string                      `yaml:"apiVersion"`
	Kind         string                      `yaml:"kind"`
	Name         string                      `yaml:"name"`
	Feature      string                      `yaml:"feature"`
	Tags         []string                    `yaml:"tags,omitempty"`
	Group        string                      `yaml:"group,omitempty"`
	Status       string                      `yaml:"status"`
	Outcome      string                      `yaml:"outcome,omitempty"`
	Reason       string                      `yaml:"reason,omitempty"`
	Error        string                      `yaml:"error,omitempty"`
	WaitingAt    time.Time                   `yaml:"waitingAt,omitempty"`
	StartedAt    time.Time                   `yaml:"startedAt,omitempty"`
	FinishedAt   time.Time                   `yaml:"finishedAt,omitempty"`
	Duration     time.Duration               `yaml:"duration,omitempty"`
	TraceID      string                      `yaml:"traceId,omitempty"`
	Branch       string                      `yaml:"branch,omitempty"`
	Commit       string                      `yaml:"commit,omitempty"`
	MergeRequest *scenarioReportMergeRequest `yaml:"mergeRequest,omitempty"`
	GitEvent     string                      `yaml:"gitEvent,omitempty"`
	GitEventAt   time.Time                   `yaml:"gitEventAt,omitempty"`
	Workflows    []scenarioReportWorkflow    `yaml:"workflows,omitempty"`
	Steps        []scenarioReportStep        `yaml:"steps"`
}

type scenarioReportMergeRequest struct {
	ID  int64  `yaml:"id"`
	URL string `yaml:"url"`
}

type scenarioReportWorkflow struct {
	ID  string `yaml:"id"`
	URL string `yaml:"url"`
}

type scenarioReportStep struct {
	Keyword string `yaml:"keyword"`
	Text    string `yaml:"text"`
	Status  string `yaml:"status,omitempty"`
	// Duration is nil until the step finished: a skipped step took 0s.
	Duration *time.Duration `yaml:"duration,omitempty"`
	Error    string         `yaml:"error,omitempty"`
}

func overviewOf(s *scenarioRecord) scenarioReport {
	outcome, reason := s.outcome()
	report := scenarioReport{
		APIVersion: reportAPIVersion,
		Kind:       "ScenarioReport",
		Name:       s.Scenario.Name,
		Feature:    s.Scenario.Location(),
		Tags:       s.tags(),
		Group:      s.Group,
		Status:     s.status,
		Outcome:    outcome,
		Reason:     reason,
		WaitingAt:  utc(s.waitingAt),
		StartedAt:  utc(s.startedAt),
		FinishedAt: utc(s.finishedAt),
		TraceID:    s.traceID,
		Branch:     s.facts.Branch,
		Commit:     s.facts.Commit,
		GitEvent:   s.facts.GitEvent,
		GitEventAt: utc(s.facts.GitEventAt),
		Steps:      make([]scenarioReportStep, 0, len(s.steps)),
	}
	if s.facts.MergeRequestID != 0 {
		report.MergeRequest = &scenarioReportMergeRequest{ID: s.facts.MergeRequestID, URL: s.facts.MergeRequestURL}
	}
	for _, w := range s.facts.Workflows {
		report.Workflows = append(report.Workflows, scenarioReportWorkflow(w))
	}
	if s.result != nil {
		report.Duration = s.result.Duration
	}
	if s.failed() {
		report.Error = errorText(s.result.Err)
	}
	for i, step := range s.steps {
		got := scenarioReportStep{Keyword: s.Keywords[i], Text: s.Scenario.Steps[i].Text}
		if step.status != "" {
			duration := step.duration
			got.Status, got.Duration, got.Error = string(step.status), &duration, errorText(step.err)
		}
		report.Steps = append(report.Steps, got)
	}
	return report
}

// bddOf is the scenario as written, each step that ran with its status and time, the error
// under the step it failed at, and the outcome.
func bddOf(s *scenarioRecord) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n", s.Scenario.Location())
	if tags := s.tags(); len(tags) > 0 {
		_, _ = b.WriteString(strings.Join(tags, " ") + "\n")
	}
	_, _ = b.WriteString("Scenario: " + s.Scenario.Name + "\n")
	if s.result != nil && s.result.SetupFailed() {
		b.WriteString("  Setup  # failed\n")
		writeBDDError(&b, s.result.Err)
	}
	for i, step := range s.steps {
		if step.status == "" {
			continue
		}
		text := s.StepText(i)
		fmt.Fprintf(&b, "  %s  # %s %s\n", text, string(step.status), step.duration)
		writeBDDArgument(&b, s.Scenario.Steps[i].Argument)
		writeBDDError(&b, step.err)
	}
	if s.result != nil && s.result.CleanupFailed() {
		b.WriteString("  Cleanup  # failed\n")
		writeBDDError(&b, s.result.Err)
	}
	if outcome, reason := s.outcome(); outcome != "" {
		_, _ = b.WriteString("Outcome: " + outcome)
		if reason != "" {
			_, _ = b.WriteString(" (" + reason + ")")
		}
		if s.started() {
			_, _ = b.WriteString(" in " + s.result.Duration.String())
		}
		b.WriteString("\n")
	}
	return b.String()
}

// bddErrorIndent lines an error's later lines up under its first.
const bddErrorIndent = "           "

func writeBDDError(b *strings.Builder, err error) {
	if err == nil {
		return
	}
	_, _ = b.WriteString("    Error: " + strings.ReplaceAll(err.Error(), "\n", "\n"+bddErrorIndent) + "\n")
}

func writeBDDArgument(b *strings.Builder, arg *messages.PickleStepArgument) {
	switch {
	case arg == nil:
	case arg.DocString != nil:
		_, _ = b.WriteString(`    """` + arg.DocString.MediaType + "\n")
		for line := range strings.Lines(arg.DocString.Content) {
			_, _ = b.WriteString("    " + strings.TrimSuffix(line, "\n") + "\n")
		}
		b.WriteString(`    """` + "\n")
	case arg.DataTable != nil:
		writeBDDTable(b, arg.DataTable)
	}
}

func writeBDDTable(b *strings.Builder, table *messages.PickleTable) {
	escape := strings.NewReplacer(`\`, `\\`, "|", `\|`, "\n", `\n`)
	var widths []int
	for _, row := range table.Rows {
		for i, cell := range row.Cells {
			if i == len(widths) {
				widths = append(widths, 0)
			}
			widths[i] = max(widths[i], utf8.RuneCountInString(escape.Replace(cell.Value)))
		}
	}
	for _, row := range table.Rows {
		b.WriteString("    |")
		for i, cell := range row.Cells {
			value := escape.Replace(cell.Value)
			_, _ = b.WriteString(" " + value + strings.Repeat(" ", widths[i]-utf8.RuneCountInString(value)) + " |")
		}
		b.WriteString("\n")
	}
}

func writeYAML(path string, v any) error {
	var b bytes.Buffer
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	if err := enc.Encode(v); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if err := enc.Close(); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return writeFile(path, b.Bytes())
}

func writeFile(path string, content []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("write: %w", err)
	}
	if err := os.WriteFile(path, content, 0o644); err != nil {
		return fmt.Errorf("write: %w", err)
	}
	return nil
}
