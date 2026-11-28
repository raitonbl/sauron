package service

type ExecutionPlan struct {
	// ID is the run's id; empty, the run makes a ULID.
	ID   string
	Name string
	Path string
	// ReportDir is where the run's report is written: absent, it is made; not empty, the run
	// is refused. Empty writes no report.
	ReportDir string
	// Monitor may be nil.
	Monitor Monitor
	// Drain, once closed, admits no further scenario and lets the running ones finish. Nil
	// never drains.
	Drain <-chan struct{}
	// Plugins are the launched plugins the report names, in alias order.
	Plugins []ReportedPlugin
}

// ReportedPlugin is a launched plugin as the report names it; File is the configuration's
// value as written.
type ReportedPlugin struct {
	Alias, Name, Version, File string
}

type PlannedFeature struct {
	ID          string
	Name        string
	Description string
	Source      Source
}

type PlannedScenario struct {
	// Scenario's Id is the scenario's ULID.
	Scenario  Scenario
	FeatureID string
	Group     string
	// Keywords are its steps' keywords as written, in order.
	Keywords []string
	// Lines are its steps' lines, in order.
	Lines []int64
	// Directory is its folder in the report, relative to the report directory, '/' separated.
	Directory string
}

// StepText is the step at index with its keyword as written, "" when it has no such step.
func (p PlannedScenario) StepText(index int) string {
	if p.Scenario.Pickle == nil || index < 0 || index >= len(p.Scenario.Steps) {
		return ""
	}
	text := p.Scenario.Steps[index].Text
	if index < len(p.Keywords) && p.Keywords[index] != "" {
		text = p.Keywords[index] + " " + text
	}
	return text
}
