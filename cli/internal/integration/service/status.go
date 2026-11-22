package service

import (
	"errors"
	"fmt"
	"slices"
)

var (
	// ErrUnknownStatus is returned when a sentence names a status Sauron does not have.
	ErrUnknownStatus = errors.New("service: unknown status")
	// ErrUnknownStartMode is returned when a sentence names a start mode Sauron does not have.
	ErrUnknownStartMode = errors.New("service: unknown start mode")
	// ErrUnexpectedStatus is returned when a workflow or job reached a status from which
	// the expected one can no longer come.
	ErrUnexpectedStatus = errors.New("service: unexpected status")
)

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

// Statuses are every Status, in the order a run goes through them.
var Statuses = []Status{StatusPending, StatusRunning, StatusWaiting, StatusSucceeded, StatusFailed, StatusCanceled, StatusSkipped}

// IsFinal reports whether a workflow or job with this status has stopped for good:
// SUCCEEDED, FAILED, CANCELED or SKIPPED. A watch that meets a final status other
// than the one it expects fails at once.
//
// WAITING is not final, but nothing moves it but a user: a watch for a final status
// that meets it fails at once too, since the automation will never move on.
func (s Status) IsFinal() bool {
	switch s {
	case StatusSucceeded, StatusFailed, StatusCanceled, StatusSkipped:
		return true
	default:
		return false
	}
}

// ParseStatus returns the Status a sentence names, such as SUCCEEDED.
func ParseStatus(s string) (Status, error) {
	if st := Status(s); slices.Contains(Statuses, st) {
		return st, nil
	}
	return "", fmt.Errorf("%w: %q", ErrUnknownStatus, s)
}

// UnmarshalText is ParseStatus, so the binder gives {status} as a Status. Its error
// is ErrUnknownStatus alone: step.Convert, its caller, names the text.
func (s *Status) UnmarshalText(text []byte) error {
	st, err := ParseStatus(string(text))
	if err != nil {
		return ErrUnknownStatus
	}
	*s = st
	return nil
}

// Reached reports whether a workflow or job seen with status got satisfies the
// expected status want, as the language reference defines it:
//
//   - got is want: it holds, even for a status that is not final;
//   - got is final and is not want: it never will, so it fails at once;
//   - got is WAITING and want is not: only a user moves it on, so it fails at once;
//   - otherwise it may still come: keep watching.
func Reached(got, want Status) (bool, error) {
	switch {
	case got == want:
		return true, nil
	case got.IsFinal():
		return false, fmt.Errorf("%w: ended %s, expected %s", ErrUnexpectedStatus, got, want)
	case got == StatusWaiting:
		return false, fmt.Errorf("%w: %s, waiting for a user, expected %s", ErrUnexpectedStatus, got, want)
	default:
		return false, nil
	}
}

// Finished reports whether a workflow or job seen with status st has stopped for good.
// A WAITING one never will without a user, so it fails at once.
func Finished(st Status) (bool, error) {
	if st == StatusWaiting {
		return false, fmt.Errorf("%w: %s, waiting for a user", ErrUnexpectedStatus, st)
	}
	return st.IsFinal(), nil
}

// StartMode says how a job starts.
type StartMode string

const (
	StartAuto   StartMode = "AUTO"
	StartManual StartMode = "MANUAL"
)

// StartModes are every StartMode.
var StartModes = []StartMode{StartAuto, StartManual}

// ParseStartMode returns the StartMode a jobs table names, AUTO or MANUAL.
func ParseStartMode(s string) (StartMode, error) {
	if m := StartMode(s); slices.Contains(StartModes, m) {
		return m, nil
	}
	return "", fmt.Errorf("%w: %q", ErrUnknownStartMode, s)
}
