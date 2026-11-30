package service

import (
	"errors"
	"fmt"
	"slices"

	"github.com/raitonbl/sauron/plugin-sdk/step"
)

var (
	ErrUnknownStatus    = errors.New("service: unknown status")
	errUnknownStartMode = errors.New("service: unknown start mode")
	// No prefix: whoever returns it adds its own.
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

// All statuses, in the order a run goes through them.
var Statuses = []Status{StatusPending, StatusRunning, StatusWaiting, StatusSucceeded, StatusFailed, StatusCanceled, StatusSkipped}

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

// Returns ErrUnknownStatus alone: step.Convert, its caller, names the text.
func (s *Status) UnmarshalText(text []byte) error {
	st, err := ParseStatus(string(text))
	if err != nil {
		return ErrUnknownStatus
	}
	*s = st
	return nil
}

// A final status other than want never becomes want, and WAITING moves on only when a
// user acts: both fail at once instead of being waited on.
func Reached(got, want Status) (bool, error) {
	switch {
	case got == want:
		return true, nil
	case got.IsFinal():
		return false, &step.MismatchError{Expected: string(want), Actual: string(got), Err: fmt.Errorf("%w: ended %s, expected %s", ErrUnexpectedStatus, got, want)}
	case got == StatusWaiting:
		return false, &step.MismatchError{Expected: string(want), Actual: string(got), Err: fmt.Errorf("%w: %s, waiting for a user, expected %s", ErrUnexpectedStatus, got, want)}
	default:
		return false, nil
	}
}

// Fails at once on WAITING, which never ends without a user.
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
