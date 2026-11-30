package expect

import (
	"context"
	"errors"
	"fmt"
	"slices"
)

// It waits until the workflow has finished, since artifacts are uploaded while it runs.
func (x Expectations[ID]) AwaitWorkflowArtifacts(ctx context.Context, names []string, list func(context.Context, ID) ([]string, error)) error {
	return x.awaitFinishedWorkflow(ctx, func(run ID, _ Run) error {
		have, err := list(ctx, run)
		if err != nil {
			return err
		}
		var missing []error
		for _, n := range names {
			if !slices.Contains(have, n) {
				missing = append(missing, fmt.Errorf("%w: the workflow has no artifact %q", ErrNotMet, n))
			}
		}
		return errors.Join(missing...)
	})
}
