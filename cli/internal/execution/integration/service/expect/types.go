package expect

import (
	"context"
	"io"
)

// The errors of a RunLocator carry the provider's prefix.
type RunLocator[ID comparable] interface {
	RequireRun() error
	// Returns an ErrNotYet error while the run has not appeared.
	CurrentRun(ctx context.Context) (ID, error)
}

// The errors of a RunSource carry the provider's prefix.
type RunSource[ID comparable] interface {
	Run(ctx context.Context, run ID) (Run, error)
	// The latest attempt of every job; Job.Start is read only when withStart is set.
	Jobs(ctx context.Context, run ID, withStart bool) ([]Job, error)
	// Only for a finished job; w's errors are wrapped.
	Log(ctx context.Context, run ID, job Job, w io.Writer) error
	Match(ref, name string) bool
}
