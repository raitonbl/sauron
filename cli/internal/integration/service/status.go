package service

import (
	"errors"
	"fmt"
	"slices"
)

var (
	ErrUnknownStatus    = errors.New("service: unknown status")
	errUnknownStartMode = errors.New("service: unknown start mode")
	// ErrUnexpectedStatus has no prefix: the provider or building block that returns it adds
	// its own.
	ErrUnexpectedStatus = errors.New("unexpected status")
)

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

// Statuses are in the order a run goes through them.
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

func ParseStatus(s string) (Status, error) {
	if st := Status(s); slices.Contains(Statuses, st) {
		return st, nil
	}
	return "", fmt.Errorf("%w: %q", ErrUnknownStatus, s)
}

// UnmarshalText returns ErrUnknownStatus alone: step.Convert, its caller, names the text.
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

// Finished fails at once on WAITING, which never ends without a user.
func Finished(st Status) (bool, error) {
	if st == StatusWaiting {
		return false, fmt.Errorf("%w: %s, waiting for a user", ErrUnexpectedStatus, st)
	}
	return st.IsFinal(), nil
}

type StartMode string

const (
	StartAuto   StartMode = "AUTO"
	StartManual StartMode = "MANUAL"
)

var StartModes = []StartMode{StartAuto, StartManual}

func parseStartMode(s string) (StartMode, error) {
	if m := StartMode(s); slices.Contains(StartModes, m) {
		return m, nil
	}
	return "", fmt.Errorf("%w: %q", errUnknownStartMode, s)
}
