package cmd

import "errors"

// ranError marks an error a command returned once its application ran; its text is the error's.
type ranError struct{ error }

func (e ranError) Unwrap() error { return e.error }

// IsUsage reports whether err came before any application ran: the command line or the configuration refused it.
func IsUsage(err error) bool {
	return !errors.As(err, new(ranError))
}
