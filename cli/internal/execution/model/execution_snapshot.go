package model

import "time"

type ExecutionSnapshot struct {
	ID, Name, Path, ReportDirectory string
	// As ExecutionSpec's.
	Project, Commit, Ref string
	Scenarios            []string
	// As ExecutionSpec's; 0 in a record kept before they were counted.
	NumberOfFeatures, NumberOfSelectedScenarios int
	Parameters                                  map[string]string
	// By preset name, the values of the scenarios tagged with it; Parameters are the others'.
	PresetParameters   map[string]map[string]string
	MaximumConcurrency int
	Tags               []string
	Description        string
	State              ExecutionState
	// Cut to 8 KiB.
	Error                                   string
	ErrorCode                               ExecutionErrorCode
	CreationDate, StartDate, CompletionDate time.Time
	Count                                   ScenarioCount
	// The last API event the snapshot reflects.
	EventID string
}
