package workflow

import "time"

// Status is the status of a workflow or a job, the same on every service.
type Status string

const (
	StatusPending   Status = "PENDING"
	StatusRunning   Status = "RUNNING"
	StatusWaiting   Status = "WAITING"
	StatusSucceeded Status = "SUCCEEDED"
	StatusFailed    Status = "FAILED"
	StatusCanceled  Status = "CANCELED"
	StatusSkipped   Status = "SKIPPED"
)

// StartMode says how a job starts.
type StartMode string

const (
	StartAuto   StartMode = "AUTO"
	StartManual StartMode = "MANUAL"
)

// Workflow is one run of a pipeline definition.
type Workflow struct {
	ID     string
	URL    string
	Status Status
	// Native is the service's own status, kept for the error that names an unmapped one.
	Native string
}

// Job is the unit of work inside a workflow, and the smallest thing Hecate looks at.
type Job struct {
	Name       string
	Stage      string
	Status     Status
	Native     string
	Start      StartMode
	StartedAt  time.Time
	FinishedAt time.Time
}
