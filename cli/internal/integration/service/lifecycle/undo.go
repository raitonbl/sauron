package lifecycle

import (
	"context"
	"errors"
	"slices"
)

type UndoOptions struct {
	MergeRequests bool
}

type entry struct {
	undo         func(context.Context) error
	mergeRequest bool
}

// Undo belongs to one scenario and is not safe for concurrent use.
type Undo struct {
	entries []entry
}

func (s *Undo) Push(undo func(context.Context) error) {
	s.entries = append(s.entries, entry{undo: undo})
}

// Run undoes a merge request only when UndoOptions.MergeRequests is set.
func (s *Undo) PushMergeRequest(undo func(context.Context) error) {
	s.entries = append(s.entries, entry{undo: undo, mergeRequest: true})
}

// Run runs the undos, the last pushed first, so what was created on top of something
// goes before it. The merge requests' are left out unless opts asks for them. An undo
// that fails does not stop the others: their errors are joined. Each undo runs at most
// once, so a second Run does nothing, and a merge request left out is not undone later.
func (s *Undo) Run(ctx context.Context, opts UndoOptions) error {
	entries := s.entries
	s.entries = nil
	errs := make([]error, 0, len(entries))
	for _, e := range slices.Backward(entries) {
		if e.mergeRequest && !opts.MergeRequests {
			continue
		}
		errs = append(errs, e.undo(ctx))
	}
	return errors.Join(errs...)
}
