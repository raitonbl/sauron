package service

import (
	"context"
	"io"
)

// Each method blocks, as the artifact expectations do, until the run or the job has
// finished, bounded by ctx. One the engine cannot serve returns its unsupported error.
type ArtifactSource interface {
	// The newest one that has not expired.
	WorkflowArtifact(ctx context.Context, name string) (Artifact, error)
	// One per matrix member, never empty.
	JobArtifact(ctx context.Context, job, path string) ([]Artifact, error)
	// The whole archive of each job, one per matrix member, never empty.
	JobArtifacts(ctx context.Context, job string) ([]Artifact, error)
}

type Artifact struct {
	// Identifies the artifact across the scenario, to fetch it once: github:artifact/<id>,
	// gitlab:job/<id> or gitlab:job/<id>/<path>.
	Key string
	// The downloaded file keeps this name: <name>.zip or the path's base name.
	Name string
	// In bytes; 0 when the service does not say.
	Size int64
	// Holds <algorithm>:<hex> when the service publishes one (sha256 only), else "".
	Digest string
	// Called once per attempt, on a w emptied before each; it marks the errors another
	// attempt may not meet with workspace.Retryable.
	Fetch func(ctx context.Context, w io.Writer) error
}
