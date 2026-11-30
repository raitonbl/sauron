package cmd

import "errors"

type failureError struct{ error }

func (e failureError) Unwrap() error { return e.error }

// Every error asFailure did not mark is a usage error: the command line or the configuration refused it.
func IsUsage(err error) bool {
	return !errors.As(err, new(failureError))
}

func asFailure(err error) error {
	if err == nil {
		return nil
	}
	return failureError{err}
}
