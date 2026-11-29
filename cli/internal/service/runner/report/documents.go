package report

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"

	"github.com/raitonbl/sauron/cli/internal/service"
)

const reportAPIVersion = "sauron.raitonbl.github.io/v1"

// maxIndexErrorBytes bounds the copy of a scenario's error on its index line.
const maxIndexErrorBytes = 300

// reportSettings is what the fold does not hold, written last in overview.yaml.
type reportSettings struct {
	Parameters         map[string]string
	MaximumConcurrency int
	Sauron             reportBuild
	Plugins            []reportPlugin
	Configuration      map[string]any
}

type executionReport struct {
	APIVersion         string                `yaml:"apiVersion"`
	Kind               string                `yaml:"kind"`
	ID                 string                `yaml:"id"`
	Name               string                `yaml:"name,omitempty"`
	State              service.State         `yaml:"state"`
	Error              string                `yaml:"error,omitempty"`
	ScenarioCount      service.ScenarioCount `yaml:"scenarioCount,flow"`
	StartDate          time.Time             `yaml:"startDate,omitempty"`
	DrainDate          time.Time             `yaml:"drainDate,omitempty"`
	CompletionDate     time.Time             `yaml:"completionDate,omitempty"`
	Feature            []reportFeature       `yaml:"feature,omitempty"`
	Path               string                `yaml:"path,omitempty"`
	Parameters         map[string]string     `yaml:"parameters,omitempty,flow"`
	MaximumConcurrency int                   `yaml:"maximumConcurrency,omitempty"`
	Sauron             reportBuild           `yaml:"sauron,flow"`
	Plugin             []reportPlugin        `yaml:"plugin,omitempty"`
	Configuration      map[string]any        `yaml:"configuration,omitempty"`
}

type reportBuild struct {
	Version string `yaml:"version,omitempty"`
	Hash    string `yaml:"hash,omitempty"`
}

type reportPlugin struct {
	Alias   string `yaml:"alias"`
	Name    string `yaml:"name"`
	Version string `yaml:"version"`
	File    string `yaml:"file,omitempty"`
}

// MarshalYAML writes the plugin on one line.
func (p reportPlugin) MarshalYAML() (any, error) {
	type plain reportPlugin
	return flowNode(plain(p))
}

type reportFeature struct {
	ID       string                `yaml:"id"`
	Name     string                `yaml:"name,omitempty"`
	Path     string                `yaml:"path,omitempty"`
	State    service.State         `yaml:"state"`
	Scenario []reportIndexScenario `yaml:"scenario,omitempty"`
}

type reportIndexScenario struct {
	ID             string                `yaml:"id"`
	Line           int64                 `yaml:"line,omitempty"`
	State          service.State         `yaml:"state"`
	Reason         service.OutcomeReason `yaml:"reason,omitempty"`
	FailedStep     *int                  `yaml:"failedStep,omitempty"`
	Name           string                `yaml:"name,omitempty"`
	Directory      string                `yaml:"directory,omitempty"`
	ExecutionGroup string                `yaml:"executionGroup,omitempty"`
	Error          string                `yaml:"error,omitempty"`
}

// MarshalYAML writes the scenario on one line, so a grep returns it whole.
func (s reportIndexScenario) MarshalYAML() (any, error) {
	type plain reportIndexScenario
	return flowNode(plain(s))
}

type scenarioReport struct {
	APIVersion     string                `yaml:"apiVersion"`
	Kind           string                `yaml:"kind"`
	ID             string                `yaml:"id"`
	ExecutionID    string                `yaml:"executionId,omitempty"`
	FeatureID      string                `yaml:"featureId,omitempty"`
	Name           string                `yaml:"name,omitempty"`
	Path           string                `yaml:"path,omitempty"`
	Line           int64                 `yaml:"line,omitempty"`
	Tag            []string              `yaml:"tag,omitempty,flow"`
	ExecutionGroup string                `yaml:"executionGroup,omitempty"`
	State          service.State         `yaml:"state"`
	Reason         service.OutcomeReason `yaml:"reason,omitempty"`
	FailedStep     *int                  `yaml:"failedStep,omitempty"`
	Error          string                `yaml:"error,omitempty"`
	WaitingDate    time.Time             `yaml:"waitingDate,omitempty"`
	StartDate      time.Time             `yaml:"startDate,omitempty"`
	CompletionDate time.Time             `yaml:"completionDate,omitempty"`
	Duration       *int64                `yaml:"duration,omitempty"`
	TraceID        string                `yaml:"traceId,omitempty"`
	Engine         *reportEngine         `yaml:"engine,omitempty"`
	Step           []reportStep          `yaml:"step,omitempty"`
}

type reportEngine struct {
	Branch       string               `yaml:"branch,omitempty"`
	Commit       string               `yaml:"commit,omitempty"`
	MergeRequest *reportMergeRequest  `yaml:"mergeRequest,omitempty,flow"`
	GitEvent     string               `yaml:"gitEvent,omitempty"`
	GitEventDate time.Time            `yaml:"gitEventDate,omitempty"`
	Workflow     []reportWorkflowLink `yaml:"workflow,omitempty,flow"`
}

type reportMergeRequest struct {
	ID  int64  `yaml:"id"`
	URL string `yaml:"url,omitempty"`
}

type reportWorkflowLink struct {
	ID  string `yaml:"id"`
	URL string `yaml:"url,omitempty"`
}

type reportStep struct {
	Index     int           `yaml:"index"`
	Line      int64         `yaml:"line,omitempty"`
	Keyword   string        `yaml:"keyword,omitempty"`
	Text      string        `yaml:"text"`
	State     service.State `yaml:"state,omitempty"`
	StartDate time.Time     `yaml:"startDate,omitempty"`
	// Duration is nil for a skipped step and one not finished.
	Duration *int64 `yaml:"duration,omitempty"`
	SpanID   string `yaml:"spanId,omitempty"`
	Error    string `yaml:"error,omitempty"`
}

func (w *Writer) executionReportOf(s *service.RunState, settings reportSettings) executionReport {
	report := executionReport{
		APIVersion:         reportAPIVersion,
		Kind:               "ExecutionReport",
		ID:                 s.ID,
		Name:               s.Name,
		State:              s.State,
		Error:              w.errorText(s.Err),
		ScenarioCount:      s.Count,
		StartDate:          w.reportTime(s.StartDate),
		DrainDate:          w.reportTime(s.DrainDate),
		CompletionDate:     w.reportTime(s.CompletionDate),
		Path:               s.Path,
		Parameters:         settings.Parameters,
		MaximumConcurrency: settings.MaximumConcurrency,
		Sauron:             settings.Sauron,
		Plugin:             settings.Plugins,
		Configuration:      settings.Configuration,
	}
	for _, f := range s.Features {
		feature := reportFeature{ID: f.ID, Name: f.Name, Path: f.Source.RelativePath(), State: f.State}
		for _, sc := range f.Scenarios {
			line := reportIndexScenario{
				ID: sc.Scenario.Id, Line: sc.Scenario.Line(), State: sc.State, Reason: sc.Reason,
				Name: sc.Scenario.Name, Directory: sc.Directory, ExecutionGroup: sc.Group,
			}
			if w.finishedNotPassed(sc) {
				line.FailedStep, line.Error = w.failedStepOf(sc), w.indexErrorOf(sc)
			}
			feature.Scenario = append(feature.Scenario, line)
		}
		report.Feature = append(report.Feature, feature)
	}
	return report
}

func (w *Writer) scenarioReportOf(s *service.RunState, sc *service.ScenarioState) scenarioReport {
	report := scenarioReport{
		APIVersion:     reportAPIVersion,
		Kind:           "ScenarioReport",
		ID:             sc.Scenario.Id,
		ExecutionID:    s.ID,
		FeatureID:      sc.FeatureID,
		Name:           sc.Scenario.Name,
		Path:           sc.Scenario.Source.RelativePath(),
		Line:           sc.Scenario.Line(),
		Tag:            sc.Tags(),
		ExecutionGroup: sc.Group,
		State:          sc.State,
		Reason:         sc.Reason,
		Error:          w.errorText(sc.Err),
		WaitingDate:    w.reportTime(sc.WaitingDate),
		StartDate:      w.reportTime(sc.StartDate),
		CompletionDate: w.reportTime(sc.CompletionDate),
		TraceID:        sc.TraceID,
		Engine:         w.engineOf(sc.Activity),
	}
	if w.finishedNotPassed(sc) {
		report.FailedStep = w.failedStepOf(sc)
	}
	if !sc.StartDate.IsZero() && !sc.CompletionDate.IsZero() {
		report.Duration = w.milliseconds(sc.Duration)
	}
	for _, step := range sc.Steps {
		got := reportStep{
			Index: step.Index, Line: step.Line, Keyword: step.Keyword, Text: step.Text, State: step.State,
			StartDate: w.reportTime(step.StartDate), SpanID: step.SpanID, Error: w.errorText(step.Err),
		}
		if step.State != "" && step.State != service.StateRunning && step.State != service.StateSkipped {
			got.Duration = w.milliseconds(step.Duration)
		}
		report.Step = append(report.Step, got)
	}
	return report
}

func (w *Writer) engineOf(f service.EngineActivity) *reportEngine {
	if f.Branch == "" && f.Commit == "" && f.MergeRequestID == 0 && f.GitEvent == "" && f.GitEventAt.IsZero() && len(f.Workflows) == 0 {
		return nil
	}
	engine := &reportEngine{Branch: f.Branch, Commit: f.Commit, GitEvent: f.GitEvent, GitEventDate: w.reportTime(f.GitEventAt)}
	if f.MergeRequestID != 0 {
		engine.MergeRequest = &reportMergeRequest{ID: f.MergeRequestID, URL: f.MergeRequestURL}
	}
	for _, w := range f.Workflows {
		engine.Workflow = append(engine.Workflow, reportWorkflowLink(w))
	}
	return engine
}

// finishedNotPassed says whether the scenario finished other than PASSED: only then are its
// failed step and error written.
func (w *Writer) finishedNotPassed(sc *service.ScenarioState) bool {
	return sc.State != service.StatePassed && sc.State != service.StateWaiting && sc.State != service.StateRunning
}

func (w *Writer) failedStepOf(sc *service.ScenarioState) *int {
	if sc.FailedStep < 0 {
		return nil
	}
	i := sc.FailedStep
	return &i
}

// indexErrorOf is the first line of the failed step's error, else of the scenario's, cut on a
// rune at maxIndexErrorBytes.
func (w *Writer) indexErrorOf(sc *service.ScenarioState) string {
	err := sc.Err
	if sc.FailedStep >= 0 && sc.FailedStep < len(sc.Steps) && sc.Steps[sc.FailedStep].Err != nil {
		err = sc.Steps[sc.FailedStep].Err
	}
	text, _, _ := strings.Cut(w.errorText(err), "\n")
	if len(text) <= maxIndexErrorBytes {
		return text
	}
	cut := maxIndexErrorBytes
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return text[:cut]
}

func (w *Writer) errorText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// reportTime is t in UTC to the millisecond, the zero time left zero.
func (w *Writer) reportTime(t time.Time) time.Time {
	if t.IsZero() {
		return t
	}
	return t.UTC().Truncate(time.Millisecond)
}

func (w *Writer) milliseconds(d time.Duration) *int64 {
	ms := d.Milliseconds()
	return &ms
}

// bddOf is the scenario as written, each step that finished with its state and time, the error
// under the step it failed at, and the outcome.
func (w *Writer) bddOf(sc *service.ScenarioState) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n", sc.Scenario.Location())
	if tags := sc.Tags(); len(tags) > 0 {
		_, _ = b.WriteString(strings.Join(tags, " ") + "\n")
	}
	_, _ = b.WriteString("Scenario: " + sc.Scenario.Name + "\n")
	if sc.SetupFailed() {
		b.WriteString("  Setup  # " + string(service.StateFailed) + "\n")
		w.writeBDDError(&b, sc.Err)
	}
	for i, step := range sc.Steps {
		if step.State == "" || step.State == service.StateRunning {
			continue
		}
		fmt.Fprintf(&b, "  %s  # %s", sc.StepText(i), step.State)
		if step.State != service.StateSkipped {
			_, _ = b.WriteString(" " + step.Duration.Round(time.Millisecond).String())
		}
		b.WriteString("\n")
		w.writeBDDArgument(&b, sc, i)
		w.writeBDDError(&b, step.Err)
	}
	if sc.CleanupFailed() {
		b.WriteString("  Cleanup  # " + string(service.StateFailed) + "\n")
		w.writeBDDError(&b, sc.Err)
	}
	if sc.State != service.StateWaiting && sc.State != service.StateRunning {
		_, _ = b.WriteString("Outcome: " + string(sc.State))
		if sc.Reason != "" {
			_, _ = b.WriteString(" (" + string(sc.Reason) + ")")
		}
		if !sc.StartDate.IsZero() {
			_, _ = b.WriteString(" in " + sc.Duration.Round(time.Millisecond).String())
		}
		b.WriteString("\n")
	}
	return b.String()
}

// bddErrorIndent lines an error's later lines up under its first.
const bddErrorIndent = "           "

func (w *Writer) writeBDDError(b *strings.Builder, err error) {
	if err == nil {
		return
	}
	_, _ = b.WriteString("    Error: " + strings.ReplaceAll(err.Error(), "\n", "\n"+bddErrorIndent) + "\n")
}

// writeBDDArgument writes step i's doc string or data table.
func (w *Writer) writeBDDArgument(b *strings.Builder, sc *service.ScenarioState, i int) {
	arg := sc.Scenario.Steps[i].Argument
	switch {
	case arg == nil:
	case arg.DocString != nil:
		_, _ = b.WriteString(`    """` + arg.DocString.MediaType + "\n")
		for line := range strings.Lines(arg.DocString.Content) {
			_, _ = b.WriteString("    " + strings.TrimSuffix(line, "\n") + "\n")
		}
		b.WriteString(`    """` + "\n")
	case arg.DataTable != nil:
		rows := make([][]string, 0, len(arg.DataTable.Rows))
		for _, row := range arg.DataTable.Rows {
			cells := make([]string, 0, len(row.Cells))
			for _, cell := range row.Cells {
				cells = append(cells, cell.Value)
			}
			rows = append(rows, cells)
		}
		w.writeBDDTable(b, rows)
	}
}

func (w *Writer) writeBDDTable(b *strings.Builder, rows [][]string) {
	escape := strings.NewReplacer(`\`, `\\`, "|", `\|`, "\n", `\n`)
	var widths []int
	for _, row := range rows {
		for i, cell := range row {
			if i == len(widths) {
				widths = append(widths, 0)
			}
			widths[i] = max(widths[i], utf8.RuneCountInString(escape.Replace(cell)))
		}
	}
	for _, row := range rows {
		b.WriteString("    |")
		for i, cell := range row {
			value := escape.Replace(cell)
			_, _ = b.WriteString(" " + value + strings.Repeat(" ", widths[i]-utf8.RuneCountInString(value)) + " |")
		}
		b.WriteString("\n")
	}
}

func flowNode(v any) (*yaml.Node, error) {
	var n yaml.Node
	if err := n.Encode(v); err != nil {
		return nil, fmt.Errorf("yaml: %w", err)
	}
	n.Style = yaml.FlowStyle
	return &n, nil
}
