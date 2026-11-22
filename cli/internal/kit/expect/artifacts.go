package expect

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/delfimarime/hecate/cli/internal/workflow"
	"github.com/delfimarime/hecate/plugin-sdk/notation"
)

// ArtifactNames reads the artifacts of a `should have the artifacts:` table, in order.
func (x Expectations) ArtifactNames(artifacts notation.Table) ([]string, error) {
	names, err := workflow.ReadArtifacts(artifacts)
	return names, x.wrap(err)
}

// AwaitArtifacts implements the workflow artifact expectations for a provider that
// keeps artifacts on the workflow: it waits until the workflow has finished, since
// artifacts are uploaded while it runs, then checks list has every one of names.
func (x Expectations) AwaitArtifacts(ctx context.Context, names []string, list func(context.Context) ([]string, error)) error {
	if err := x.src.Require(); err != nil {
		return err //nolint:wrapcheck // the source's own error, already prefixed
	}
	return x.wrap(Await(ctx, x.src.Run, func(r Run) (string, bool, error) {
		st, err := r.state()
		if err != nil {
			return "", false, err
		}
		if done, err := finished("workflow", st); err != nil || !done {
			return "the workflow is " + string(st), false, err
		}
		have, err := list(ctx)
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
	}))
}
