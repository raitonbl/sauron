package service

import (
	"context"
	"io"
)

// ArtifactSource finds the engine's artifacts for the built-in tools; no sentence calls
// it. Each method waits, as the artifact expectations do, until the run (GitHub) or the
// job (GitLab) has finished, bounded by ctx, then returns what it found or an error
// naming what is missing. One that the engine cannot serve returns its ErrUnsupported.
type ArtifactSource interface {
	// WorkflowArtifact is the artifact name of the workflow the scenario follows: the
	// newest one that has not expired.
	WorkflowArtifact(ctx context.Context, name string) (Artifact, error)
	// JobArtifact is the file at path in the artifacts of each job named job, one per
	// matrix member, never empty.
	JobArtifact(ctx context.Context, job, path string) ([]Artifact, error)
	// JobArtifacts is the whole artifacts archive of each job named job, one per matrix
	// member, never empty.
	JobArtifacts(ctx context.Context, job string) ([]Artifact, error)
}

// Artifact is a file an engine keeps, described before it is fetched.
type Artifact struct {
	// Key identifies the artifact across the scenario, to fetch it once:
	// github:artifact/<id>, gitlab:job/<id> or gitlab:job/<id>/<path>.
	Key string
	// Name is the artifact's file name, which the downloaded file keeps, such as
	// <name>.zip or the path's base name.
	Name string
	// Size is its size in bytes, or 0 when the service does not say.
	Size int64
	// Digest is <algorithm>:<hex> when the service publishes one (sha256 only), else "".
	Digest string
	// Fetch writes the artifact's content to w. It is called once per attempt, on a w
	// emptied before each; it marks the errors another attempt may not meet with
	// workspace.Retryable.
	Fetch func(ctx context.Context, w io.Writer) error
}
