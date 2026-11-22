// Package undo keeps what a scenario must undo once it has run. A provider pushes an
// undo function at the moment it creates something on its service (a branch, a merge
// request, a run), and the scenario's cleanup runs them.
package undo

import (
	"context"
	"errors"
	"slices"
)

// Stack is the undo functions of one scenario's provider. Like the provider's state,
// it belongs to one scenario and is not safe for concurrent use.
type Stack struct {
	undos []func(context.Context) error
}

// Push adds the undo of something just created.
func (s *Stack) Push(undo func(context.Context) error) {
	s.undos = append(s.undos, undo)
}

// Run runs every undo, the last pushed first, so what was created on top of something
// goes before it. An undo that fails does not stop the others: their errors are
// joined. Each undo runs once, so a second Run does nothing.
func (s *Stack) Run(ctx context.Context) error {
	undos := s.undos
	s.undos = nil
	errs := make([]error, 0, len(undos))
	for _, undo := range slices.Backward(undos) {
		errs = append(errs, undo(ctx))
	}
	return errors.Join(errs...)
}
