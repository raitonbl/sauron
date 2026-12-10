package service

import "errors"

var (
	ErrGroupTag                 = errors.New("group")
	ErrExecutionNotFound        = errors.New("service: no such execution")
	ErrNameTaken                = errors.New("service: name used by a kept execution of the project")
	ErrExecutionNotFinished     = errors.New("service: the execution has not finished")
	ErrExecutionAlreadyFinished = errors.New("service: the execution has finished")
	ErrShuttingDown             = errors.New("service: shutting down")
)

// Marks a Runner's error as a failure to load its plan from the project; the text is Err's.
type PlanLoadError struct{ Err error }

func (e *PlanLoadError) Error() string {
	return e.Err.Error()
}

func (e *PlanLoadError) Unwrap() error {
	return e.Err
}

var (
	ErrProjectNotFound = errors.New("service: no such project")
	ErrProjectRunning  = errors.New("service: an execution of the project runs")
	ErrCommitChanged   = errors.New("service: the project was fetched again: its clone is no longer at that commit")
	ErrPresetNotFound  = errors.New("service: no such preset")
	ErrPresetExists    = errors.New("service: a preset of that name exists")
)
