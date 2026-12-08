package model

import "time"

type ExecutionSnapshot struct {
	ID, Name, Path, ReportDirectory string
	// As ExecutionSpec's.
	Project, Commit string
	Scenarios       []string
	Parameters      map[string]string
	// By preset name, the values of the scenarios tagged with it; Parameters are the others'.
	PresetParameters   map[string]map[string]string
	MaximumConcurrency int
	Tags               []string
	Description        string
	State              ExecutionState
	// Cut to 8 KiB.
	Error                                   string
	CreationDate, StartDate, CompletionDate time.Time
	Count                                   ScenarioCount
	// The last API event the snapshot reflects.
	EventID string
}
