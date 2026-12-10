package report

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"

	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
)

const reportAPIVersion = "sauron.raitonbl.github.io/v2"

const maxOverviewErrorBytes = 300

// What the run state does not hold; written last in overview.yaml.
type reportSettings struct {
	Parameters         map[string]string
	PresetParameters   map[string]map[string]string
	MaximumConcurrency int
	Sauron             reportBuild
	Plugins            []reportPlugin
	Configuration      map[string]any
}

type executionReport struct {
	APIVersion     string               `yaml:"apiVersion"`
	Kind           string               `yaml:"kind"`
	ID             string               `yaml:"id"`
	Name           string               `yaml:"name,omitempty"`
	State          model.ExecutionState `yaml:"state"`
	Error          string               `yaml:"error,omitempty"`
	ScenarioCount  model.ScenarioCount  `yaml:"scenarioCount,flow"`
	StartDate      time.Time            `yaml:"startDate,omitempty"`
	DrainDate      time.Time            `yaml:"drainDate,omitempty"`
	CompletionDate time.Time            `yaml:"completionDate,omitempty"`
	Feature        []reportFeature      `yaml:"feature,omitempty"`
	Path           string               `yaml:"path,omitempty"`
	Parameters     map[string]string    `yaml:"parameters,omitempty,flow"`
	// By preset name, the values of the scenarios tagged with it.
	PresetParameters   map[string]map[string]string `yaml:"presetParameters,omitempty"`
	MaximumConcurrency int                          `yaml:"maximumConcurrency,omitempty"`
	Sauron             reportBuild                  `yaml:"sauron,flow"`
	Plugin             []reportPlugin               `yaml:"plugin,omitempty"`
	Configuration      map[string]any               `yaml:"configuration,omitempty"`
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

// Writes the plugin on one line.
func (p reportPlugin) MarshalYAML() (any, error) {
	type plain reportPlugin
	return flowNode(plain(p))
}

type reportFeature struct {
	ID       string             `yaml:"id"`
	Name     string             `yaml:"name,omitempty"`
	Path     string             `yaml:"path,omitempty"`
	State    model.State        `yaml:"state"`
	Scenario []overviewScenario `yaml:"scenario,omitempty"`
}

type overviewScenario struct {
	ID             string              `yaml:"id"`
	Line           int64               `yaml:"line,omitempty"`
	State          model.State         `yaml:"state"`
	Reason         model.OutcomeReason `yaml:"reason,omitempty"`
	FailedStep     *int                `yaml:"failedStep,omitempty"`
	Name           string              `yaml:"name,omitempty"`
	Directory      string              `yaml:"directory,omitempty"`
	ExecutionGroup string              `yaml:"executionGroup,omitempty"`
	Preset         string              `yaml:"preset,omitempty"`
	Error          string              `yaml:"error,omitempty"`
}

// Writes the scenario on one line, so a grep returns it whole.
func (s overviewScenario) MarshalYAML() (any, error) {
	type plain overviewScenario
	return flowNode(plain(s))
}

type scenarioReport struct {
	APIVersion     string   `yaml:"apiVersion"`
	Kind           string   `yaml:"kind"`
	ID             string   `yaml:"id"`
	ExecutionID    string   `yaml:"executionId,omitempty"`
	FeatureID      string   `yaml:"featureId,omitempty"`
	Name           string   `yaml:"name,omitempty"`
	Path           string   `yaml:"path,omitempty"`
	Line           int64    `yaml:"line,omitempty"`
	Tag            []string `yaml:"tag,omitempty,flow"`
	ExecutionGroup string   `yaml:"executionGroup,omitempty"`
	Preset         string   `yaml:"preset,omitempty"`
	// The values the scenario read, when it has a preset; overview.yaml's are the others'.
	Parameters     map[string]string   `yaml:"parameters,omitempty,flow"`
	State          model.State         `yaml:"state"`
	Reason         model.OutcomeReason `yaml:"reason,omitempty"`
	FailedStep     *int                `yaml:"failedStep,omitempty"`
	Error          string              `yaml:"error,omitempty"`
	PendingDate    time.Time           `yaml:"pendingDate,omitempty"`
	StartDate      time.Time           `yaml:"startDate,omitempty"`
	CompletionDate time.Time           `yaml:"completionDate,omitempty"`
	Duration       *int64              `yaml:"duration,omitempty"`
	TraceID        string              `yaml:"traceId,omitempty"`
	Engine         *reportEngine       `yaml:"engine,omitempty"`
	Step           []reportStep        `yaml:"step,omitempty"`
}

type reportEngine struct {
	Branch        string               `yaml:"branch,omitempty"`
	Commit        string               `yaml:"commit,omitempty"`
	CommitMessage string               `yaml:"commitMessage,omitempty"`
	CommitURL     string               `yaml:"commitUrl,omitempty"`
	MergeRequest  *reportMergeRequest  `yaml:"mergeRequest,omitempty,flow"`
	GitEvent      string               `yaml:"gitEvent,omitempty"`
	GitEventDate  time.Time            `yaml:"gitEventDate,omitempty"`
	Workflow      []reportWorkflowLink `yaml:"workflow,omitempty,flow"`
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
	Index     int         `yaml:"index"`
	Line      int64       `yaml:"line,omitempty"`
	Keyword   string      `yaml:"keyword,omitempty"`
	Text      string      `yaml:"text"`
	State     model.State `yaml:"state,omitempty"`
	StartDate time.Time   `yaml:"startDate,omitempty"`
	// Nil for a skipped step and one not finished.
	Duration *int64 `yaml:"duration,omitempty"`
	SpanID   string `yaml:"spanId,omitempty"`
	Error    string `yaml:"error,omitempty"`
	Expected string `yaml:"expected,omitempty"`
	Actual   string `yaml:"actual,omitempty"`
}

func (w *Writer) executionReportOf(s *model.RunState, settings reportSettings) executionReport {
	report := executionReport{
		APIVersion:         reportAPIVersion,
		Kind:               "ExecutionReport",
		ID:                 s.ID,
		Name:               s.Name,
		State:              s.State,
		Error:              model.ErrorText(s.Err),
		ScenarioCount:      s.Count,
		StartDate:          w.reportTime(s.StartDate),
		DrainDate:          w.reportTime(s.DrainDate),
		CompletionDate:     w.reportTime(s.CompletionDate),
		Path:               s.Path,
		Parameters:         settings.Parameters,
		PresetParameters:   settings.PresetParameters,
		MaximumConcurrency: settings.MaximumConcurrency,
		Sauron:             settings.Sauron,
		Plugin:             settings.Plugins,
		Configuration:      settings.Configuration,
	}
	for _, f := range s.Features {
		feature := reportFeature{ID: f.ID, Name: f.Name, Path: f.Source.DisplayPath(), State: f.State}
		for _, sc := range f.Scenarios {
			line := overviewScenario{
				ID: sc.Pickle.Id, Line: sc.Pickle.Line(), State: sc.State, Reason: sc.Reason,
				Name: sc.Pickle.Name, Directory: sc.Directory, ExecutionGroup: sc.Group, Preset: service.PresetAmong(sc.Pickle.Pickle, settings.PresetParameters),
			}
			if w.finishedNotPassed(sc) {
				line.FailedStep, line.Error = w.failedStepOf(sc), w.overviewErrorOf(sc)
			}
			feature.Scenario = append(feature.Scenario, line)
		}
		report.Feature = append(report.Feature, feature)
	}
	return report
}

func (w *Writer) scenarioReportOf(s *model.RunState, sc *model.ScenarioState) scenarioReport {
	report := scenarioReport{
		APIVersion:     reportAPIVersion,
		Kind:           "ScenarioReport",
		ID:             sc.Pickle.Id,
		ExecutionID:    s.ID,
		FeatureID:      sc.FeatureID,
		Name:           sc.Pickle.Name,
		Path:           sc.Pickle.Source.DisplayPath(),
		Line:           sc.Pickle.Line(),
		Tag:            sc.Tags(),
		ExecutionGroup: sc.Group,
		Preset:         service.PresetAmong(sc.Pickle.Pickle, w.settings.PresetParameters),
		State:          sc.State,
		Reason:         sc.Reason,
		Error:          model.ErrorText(sc.Err),
		PendingDate:    w.reportTime(sc.PendingDate),
		StartDate:      w.reportTime(sc.StartDate),
		CompletionDate: w.reportTime(sc.CompletionDate),
		TraceID:        sc.TraceID,
		Engine:         w.engineOf(sc.Activity),
	}
	if report.Preset != "" {
		report.Parameters = w.settings.PresetParameters[report.Preset]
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
			StartDate: w.reportTime(step.StartDate), SpanID: step.SpanID, Error: model.ErrorText(step.Err),
			Expected: step.Expected, Actual: step.Actual,
		}
		if step.Ran() {
			got.Duration = w.milliseconds(step.Duration)
		}
		report.Step = append(report.Step, got)
	}
	return report
}

func (w *Writer) engineOf(activity model.EngineActivity) *reportEngine {
	if activity.IsZero() {
		return nil
	}
	engine := &reportEngine{
		Branch: activity.Branch, Commit: activity.Commit, CommitMessage: activity.CommitMessage, CommitURL: activity.CommitURL,
		GitEvent: activity.GitEvent, GitEventDate: w.reportTime(activity.GitEventAt),
	}
	if activity.MergeRequestID != 0 {
		engine.MergeRequest = &reportMergeRequest{ID: activity.MergeRequestID, URL: activity.MergeRequestURL}
	}
	for _, workflow := range activity.Workflows {
		engine.Workflow = append(engine.Workflow, reportWorkflowLink(workflow))
	}
	return engine
}

// Only then are its failed step and error written.
func (w *Writer) finishedNotPassed(sc *model.ScenarioState) bool {
	return sc.State.Finished() && sc.State != model.StatePassed
}

func (w *Writer) failedStepOf(sc *model.ScenarioState) *int {
	if sc.FailedStepIndex < 0 {
		return nil
	}
	i := sc.FailedStepIndex
	return &i
}

// The first line of the failed step's error, else of the scenario's, cut on a rune.
func (w *Writer) overviewErrorOf(sc *model.ScenarioState) string {
	err := sc.Err
	if sc.FailedStepIndex >= 0 && sc.FailedStepIndex < len(sc.Steps) && sc.Steps[sc.FailedStepIndex].Err != nil {
		err = sc.Steps[sc.FailedStepIndex].Err
	}
	text, _, _ := strings.Cut(model.ErrorText(err), "\n")
	if len(text) <= maxOverviewErrorBytes {
		return text
	}
	return strings.ToValidUTF8(text[:maxOverviewErrorBytes], "")
}

// Returns t in UTC to the millisecond; the zero time stays zero.
func (w *Writer) reportTime(t time.Time) time.Time {
	return t.UTC().Truncate(time.Millisecond)
}

func (w *Writer) milliseconds(d time.Duration) *int64 {
	ms := d.Milliseconds()
	return &ms
}

func (w *Writer) bddOf(sc *model.ScenarioState) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n", sc.Pickle.Location())
	if tags := sc.Tags(); len(tags) > 0 {
		_, _ = b.WriteString(strings.Join(tags, " ") + "\n")
	}
	_, _ = b.WriteString("Scenario: " + sc.Pickle.Name + "\n")
	if sc.SetupFailed() {
		b.WriteString("  Setup  # " + string(model.StateFailed) + "\n")
		w.writeBDDError(&b, sc.Err)
	}
	for i, step := range sc.Steps {
		if !step.State.Finished() {
			continue
		}
		fmt.Fprintf(&b, "  %s  # %s", sc.StepText(i), step.State)
		if step.State != model.StateSkipped {
			_, _ = b.WriteString(" " + step.Duration.Round(time.Millisecond).String())
		}
		b.WriteString("\n")
		w.writeBDDArgument(&b, sc, i)
		w.writeBDDError(&b, step.Err)
	}
	if sc.CleanupFailed() {
		b.WriteString("  Cleanup  # " + string(model.StateFailed) + "\n")
		w.writeBDDError(&b, sc.Err)
	}
	if sc.State.Finished() {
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

// Lines an error's later lines up under its first.
const bddErrorIndent = "           "

func (w *Writer) writeBDDError(b *strings.Builder, err error) {
	if err == nil {
		return
	}
	_, _ = b.WriteString("    Error: " + strings.ReplaceAll(err.Error(), "\n", "\n"+bddErrorIndent) + "\n")
}

func (w *Writer) writeBDDArgument(b *strings.Builder, sc *model.ScenarioState, i int) {
	arg := sc.Pickle.Steps[i].Argument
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
