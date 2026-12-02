package lifecycle

import (
	"context"
	"errors"
	"slices"
)

type UndoOptions struct {
	MergeRequests bool
}

type undoEntry struct {
	undo         func(context.Context) error
	mergeRequest bool
}

// Belongs to one scenario and is not safe for concurrent use.
type UndoStack struct {
	entries []undoEntry
}

func (s *UndoStack) Push(undo func(context.Context) error) {
	s.entries = append(s.entries, undoEntry{undo: undo})
}

func (s *UndoStack) PushMergeRequest(undo func(context.Context) error) {
	s.entries = append(s.entries, undoEntry{undo: undo, mergeRequest: true})
}

// Last pushed first, so what was created on top of something goes before it; an undo that
// fails does not stop the others. Each undo runs at most once: a merge request left out by
// opts is not undone by a later Run.
func (s *UndoStack) Run(ctx context.Context, opts UndoOptions) error {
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
