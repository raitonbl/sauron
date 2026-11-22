package lifecycle

import (
	"context"
	"errors"
	"slices"
)

// UndoOptions says which optional undos a Run includes. Branches and runs are always undone.
type UndoOptions struct {
	// MergeRequests also closes the merge requests the scenario opened.
	MergeRequests bool
}

type entry struct {
	undo         func(context.Context) error
	mergeRequest bool
}

// Undo is the undo functions of one scenario's provider. Like the provider's state,
// it belongs to one scenario and is not safe for concurrent use.
type Undo struct {
	entries []entry
}

// Push adds the undo of something just created that is always undone: a branch or a run.
func (s *Undo) Push(undo func(context.Context) error) {
	s.entries = append(s.entries, entry{undo: undo})
}

// PushMergeRequest adds the undo of a merge request just opened, which Run closes only
// when UndoOptions.MergeRequests is set.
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
