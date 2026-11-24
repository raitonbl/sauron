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

// reportFileWriter writes the files of the report an event changes.
type reportFileWriter interface {
	write(e service.Event) error
}

// reportDirectoryWriter is the monitor that writes the run's report as its events arrive: the
// run's overview.yaml, and each scenario's overview.yaml and bdd.txt, rewritten whole on each
// event that changes them. A file that cannot be written fails the run, never a scenario:
// the first error is kept for Close, and the writing goes on.
type reportDirectoryWriter struct {
	scenarios *scenarioRecords
	writers   []reportFileWriter
	err       error
}

// newReportDirectoryWriter makes dir, with its parents, or takes it when it is empty: a run
// never mixes its report with another's.
func newReportDirectoryWriter(dir string, features []service.Feature, build config.BuildInfo, cfg config.Configuration) (*reportDirectoryWriter, error) {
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
	dirs := newScenarioDirectories(dir, features)
	scenarios := newScenarioRecords(features)
	return &reportDirectoryWriter{
		scenarios: scenarios,
		writers: []reportFileWriter{
			newRunOverviewWriter(dirs, scenarios, build, cfg),
			&scenarioOverviewWriter{scenarioDirectories: dirs, scenarios: scenarios},
			&scenarioBDDWriter{scenarioDirectories: dirs, scenarios: scenarios},
		},
	}, nil
}

// Notify gives RunFinished the first error of a write, so the run's overview fails the run as
// Close does.
func (w *reportDirectoryWriter) Notify(e service.Event) {
	if finished, ok := e.(service.RunFinished); ok && w.err != nil {
		finished.Err = errors.Join(finished.Err, w.err)
		e = finished
	}
	w.scenarios.record(e)
	for _, writer := range w.writers {
		if err := writer.write(e); err != nil && w.err == nil {
			w.err = fmt.Errorf("execution: report: %w", err)
		}
	}
}

// Close gives the first error of a write.
func (w *reportDirectoryWriter) Close() error {
	return w.err
}

// scenarioRecords is what the report knows of each scenario, from its events.
type scenarioRecords struct {
	// written is every scenario, by feature file, in the order written.
	written []*scenarioRecord
	byKey   map[scenarioKey]*scenarioRecord
}

type scenarioRecord struct {
	// scenario is the plan's.
	scenario service.Scenario
	group    string
	// keywords are its steps', in order.
	keywords   []string
	status     string
	waitingAt  time.Time
	startedAt  time.Time
	finishedAt time.Time
	traceID    string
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

func newScenarioRecords(features []service.Feature) *scenarioRecords {
	r := &scenarioRecords{byKey: map[scenarioKey]*scenarioRecord{}}
	for _, f := range features {
		for _, p := range f.Pickles {
			s := &scenarioRecord{
				scenario: service.Scenario{Source: f.Source, Pickle: p},
				group:    f.GroupOf(p),
				status:   "pending",
				steps:    make([]stepRecord, len(p.Steps)),
			}
			for _, step := range p.Steps {
				s.keywords = append(s.keywords, f.KeywordOf(step))
			}
			r.written = append(r.written, s)
			r.byKey[keyOf(s.scenario)] = s
		}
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
	case service.ScenarioFinished:
		s = e.Result.Scenario
	default:
		return nil
	}
	return r.byKey[keyOf(s)]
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

func (s *scenarioRecord) feature() string {
	return fmt.Sprintf("%s:%d", s.scenario.Source.Path, s.scenario.Line())
}

func (s *scenarioRecord) tags() []string {
	tags := make([]string, 0, len(s.scenario.Tags))
	for _, t := range s.scenario.Tags {
		tags = append(tags, t.Name)
	}
	return tags
}

// failed says whether the scenario finished failed or errored.
func (s *scenarioRecord) failed() bool {
	return s.result != nil && (s.result.Outcome == service.OutcomeFailed || s.result.Outcome == service.OutcomeErrored)
}

// setupFailed says whether the scenario failed after it started and before its first step.
func (s *scenarioRecord) setupFailed() bool {
	return s.failed() && s.started() && s.result.Step == 0
}

// cleanupFailed says whether the scenario failed after the step it stopped at passed.
func (s *scenarioRecord) cleanupFailed() bool {
	return s.failed() && s.result.Step > 0 && s.result.StepStatus == service.StepStatusPassed
}

// outcome is its outcome and reason, "" until it finished.
func (s *scenarioRecord) outcome() (outcome, reason string) {
	if s.result == nil {
		return "", ""
	}
	return s.result.Outcome.String(), reasonText(s.result.Reason)
}

func reasonText(r service.OutcomeReason) string {
	switch r {
	case service.OutcomeReasonUndefined:
		return "undefined"
	case service.OutcomeReasonTimedOut:
		return "timed-out"
	case service.OutcomeReasonNoSteps:
		return "no-steps"
	case service.OutcomeReasonCancelled:
		return "cancelled"
	case service.OutcomeReasonDrained:
		return "drained"
	default:
		return ""
	}
}

func stepStatusText(s service.StepStatus) string {
	switch s {
	case service.StepStatusPassed:
		return "passed"
	case service.StepStatusFailed:
		return "failed"
	case service.StepStatusSkipped:
		return "skipped"
	case service.StepStatusUndefined:
		return "undefined"
	case service.StepStatusPending:
		return "pending"
	default:
		return ""
	}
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

// runOverviewWriter writes <dir>/overview.yaml: the run, its configuration without a secret
// or a parameter, and an index of its scenarios. It reads status: running until the run
// finished, and only then has a verdict.
type runOverviewWriter struct {
	scenarioDirectories
	scenarios *scenarioRecords
	report    runReport
}

func newRunOverviewWriter(dirs scenarioDirectories, scenarios *scenarioRecords, build config.BuildInfo, cfg config.Configuration) *runOverviewWriter {
	plugins := make([]runReportPlugin, 0, len(cfg.Plugins))
	for name, p := range cfg.Plugins {
		plugins = append(plugins, runReportPlugin{Name: name, File: p.File})
	}
	slices.SortFunc(plugins, func(a, b runReportPlugin) int { return strings.Compare(a.Name, b.Name) })
	return &runOverviewWriter{
		scenarioDirectories: dirs,
		scenarios:           scenarios,
		report: runReport{
			APIVersion:    reportAPIVersion,
			Kind:          "RunReport",
			Metadata:      runReportMetadata{CLI: runReportCLI{Version: build.Version, Hash: build.Hash}},
			Status:        "running",
			Configuration: cfg.Public(),
			Plugins:       plugins,
		},
	}
}

func (w *runOverviewWriter) write(e service.Event) error {
	switch e := e.(type) {
	case service.RunStarted:
		w.report.Metadata.ID, w.report.StartedAt = e.RunID, utc(e.At)
	case service.RunDraining:
		w.report.Drained, w.report.DrainedAt = true, utc(e.At)
	case service.ScenarioFinished:
	case service.RunFinished:
		w.report.Status, w.report.FinishedAt, w.report.Error = "finished", utc(e.At), errorText(e.Err)
	default:
		return nil
	}
	return writeYAML(filepath.Join(w.root, "overview.yaml"), w.overview())
}

func (w *runOverviewWriter) overview() runReport {
	report := w.report
	report.Totals = runReportTotals{Scenarios: len(w.scenarios.written)}
	report.Scenarios = make([]runReportScenarios, 0, len(w.scenarios.written))
	passed := report.Error == ""
	for _, s := range w.scenarios.written {
		outcome, reason := s.outcome()
		report.Scenarios = append(report.Scenarios, runReportScenarios{
			Name: s.scenario.Name, Feature: s.feature(), Group: s.group, Directory: w.relativeOf(s.scenario), Outcome: outcome, Reason: reason,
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
	APIVersion string               `yaml:"apiVersion"`
	Kind       string               `yaml:"kind"`
	Name       string               `yaml:"name"`
	Feature    string               `yaml:"feature"`
	Tags       []string             `yaml:"tags,omitempty"`
	Group      string               `yaml:"group,omitempty"`
	Status     string               `yaml:"status"`
	Outcome    string               `yaml:"outcome,omitempty"`
	Reason     string               `yaml:"reason,omitempty"`
	Error      string               `yaml:"error,omitempty"`
	WaitingAt  time.Time            `yaml:"waitingAt,omitempty"`
	StartedAt  time.Time            `yaml:"startedAt,omitempty"`
	FinishedAt time.Time            `yaml:"finishedAt,omitempty"`
	Duration   time.Duration        `yaml:"duration,omitempty"`
	TraceID    string               `yaml:"traceId,omitempty"`
	Steps      []scenarioReportStep `yaml:"steps"`
}

type scenarioReportStep struct {
	Keyword string `yaml:"keyword"`
	Text    string `yaml:"text"`
	Status  string `yaml:"status,omitempty"`
	// Duration is nil until the step finished: a skipped step took 0s.
	Duration *time.Duration `yaml:"duration,omitempty"`
	Error    string         `yaml:"error,omitempty"`
}

// scenarioOverviewWriter writes each scenario's overview.yaml, from the run's start on.
type scenarioOverviewWriter struct {
	scenarioDirectories
	scenarios *scenarioRecords
}

func (w *scenarioOverviewWriter) write(e service.Event) error {
	return eachChanged(w.scenarios, e, func(s *scenarioRecord) error {
		return writeYAML(filepath.Join(w.of(s.scenario), "overview.yaml"), overviewOf(s))
	})
}

func overviewOf(s *scenarioRecord) scenarioReport {
	outcome, reason := s.outcome()
	report := scenarioReport{
		APIVersion: reportAPIVersion,
		Kind:       "ScenarioReport",
		Name:       s.scenario.Name,
		Feature:    s.feature(),
		Tags:       s.tags(),
		Group:      s.group,
		Status:     s.status,
		Outcome:    outcome,
		Reason:     reason,
		WaitingAt:  utc(s.waitingAt),
		StartedAt:  utc(s.startedAt),
		FinishedAt: utc(s.finishedAt),
		TraceID:    s.traceID,
		Steps:      make([]scenarioReportStep, 0, len(s.steps)),
	}
	if s.result != nil {
		report.Duration = s.result.Duration
	}
	if s.failed() {
		report.Error = errorText(s.result.Err)
	}
	for i, step := range s.steps {
		got := scenarioReportStep{Keyword: s.keywords[i], Text: s.scenario.Steps[i].Text}
		if step.status != 0 {
			duration := step.duration
			got.Status, got.Duration, got.Error = stepStatusText(step.status), &duration, errorText(step.err)
		}
		report.Steps = append(report.Steps, got)
	}
	return report
}

// scenarioBDDWriter writes each scenario's bdd.txt: the scenario as written, each step that
// ran with its status and time, the error under the step it failed at, and the outcome.
type scenarioBDDWriter struct {
	scenarioDirectories
	scenarios *scenarioRecords
}

func (w *scenarioBDDWriter) write(e service.Event) error {
	return eachChanged(w.scenarios, e, func(s *scenarioRecord) error {
		return writeFile(filepath.Join(w.of(s.scenario), "bdd.txt"), []byte(bddOf(s)))
	})
}

func bddOf(s *scenarioRecord) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n", s.feature())
	if tags := s.tags(); len(tags) > 0 {
		_, _ = b.WriteString(strings.Join(tags, " ") + "\n")
	}
	_, _ = b.WriteString("Scenario: " + s.scenario.Name + "\n")
	if s.setupFailed() {
		b.WriteString("  Setup  # failed\n")
		writeBDDError(&b, s.result.Err)
	}
	for i, step := range s.steps {
		if step.status == 0 {
			continue
		}
		text := s.scenario.Steps[i].Text
		if keyword := s.keywords[i]; keyword != "" {
			text = keyword + " " + text
		}
		fmt.Fprintf(&b, "  %s  # %s %s\n", text, stepStatusText(step.status), step.duration)
		writeBDDArgument(&b, s.scenario.Steps[i].Argument)
		writeBDDError(&b, step.err)
	}
	if s.cleanupFailed() {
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

// eachChanged calls write for every scenario e changes the files of: all of them when the run
// starts.
func eachChanged(scenarios *scenarioRecords, e service.Event, write func(s *scenarioRecord) error) error {
	switch e.(type) {
	case service.RunStarted:
		var errs []error
		for _, s := range scenarios.written {
			errs = append(errs, write(s))
		}
		return errors.Join(errs...)
	case service.ScenarioWaiting, service.ScenarioStarted, service.StepFinished, service.ScenarioFinished:
		if s := scenarios.of(e); s != nil {
			return write(s)
		}
	}
	return nil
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
