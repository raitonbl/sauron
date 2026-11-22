package expect

import (
	"context"
	"errors"
	"fmt"
	"slices"
)

// AwaitArtifacts implements the workflow artifact expectations for a provider that
// keeps artifacts on the workflow: it waits until the workflow has finished, since
// artifacts are uploaded while it runs, then checks list, given the run, has every
// one of names.
func (x Expectations[ID]) AwaitArtifacts(ctx context.Context, names []string, list func(context.Context, ID) ([]string, error)) error {
	return await(ctx, x, x.src.Run, func(run ID, r Run) (string, bool, error) {
		st, err := r.state()
		if err != nil {
			return "", false, err
		}
		if done, err := workflowFinished(st); err != nil || !done {
			return "the workflow is " + string(st), false, err
		}
		have, err := list(ctx, run)
		if err != nil {
			return "", false, err
		}
		var missing []error
		for _, n := range names {
			if !slices.Contains(have, n) {
				missing = append(missing, fmt.Errorf("%w: the workflow has no artifact %q", ErrNotMet, n))
			}
		}
		return "", true, errors.Join(missing...)
	})
}
