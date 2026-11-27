package service

type ExecutionPlan struct {
	Path string
	// ReportDir is where the run's report is written: absent, it is made; not empty, the run
	// is refused. Empty writes no report.
	ReportDir string
	// Monitor may be nil.
	Monitor Monitor
	// Drain, once closed, admits no further scenario and lets the running ones finish. Nil
	// never drains.
	Drain <-chan struct{}
}

type PlannedScenario struct {
	Scenario Scenario
	Group    string
	// Keywords are its steps' keywords as written, in order.
	Keywords []string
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
