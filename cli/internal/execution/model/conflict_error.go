package model

import "errors"

// Every clash of a Schedule, the name's first.
type ConflictError struct{ Conflicts []error }

func (e *ConflictError) Error() string { return errors.Join(e.Conflicts...).Error() }

func (e *ConflictError) Unwrap() []error { return e.Conflicts }
