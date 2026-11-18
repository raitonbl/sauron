package workflow

import (
	"context"
	"errors"
	"io"
)

// ErrUnsupported marks what a service cannot do or report. Hecate never approximates:
// the expectation fails with this error and the reason.
var ErrUnsupported = errors.New("workflow: unsupported by this service")

// Adapter is the one service definition every CI service implements: GitLab, GitHub
// and Argo Workflows natively (pkg/builtin/workflow), any other through a go-plugin
// binary. Draft: the method set grows with the vocabulary, and the gRPC contract is
// derived from it.
type Adapter interface {
	// Capabilities says what the service supports, so an unsupported sentence is
	// rejected before the scenario runs.
	Capabilities(ctx context.Context) (Capabilities, error)
	// Submit starts a workflow directly, with parameters.
	Submit(ctx context.Context, req SubmitRequest) (*Workflow, error)
	// Workflow reads one workflow.
	Workflow(ctx context.Context, project, id string) (*Workflow, error)
	// Jobs lists the latest attempt of every job of a workflow.
	Jobs(ctx context.Context, project, workflowID string) ([]Job, error)
	// TriggerJob starts a job waiting for a person.
	TriggerJob(ctx context.Context, req TriggerJobRequest) error
	// JobLog reads a job's log.
	JobLog(ctx context.Context, project, workflowID, job string) (io.ReadCloser, error)
}

// Capabilities lists what a service supports beyond the common model.
type Capabilities struct {
	GitEvents         bool
	Stages            bool
	WorkflowArtifacts bool
	JobArtifacts      bool
	JobParameters     bool
	Statuses          []Status
}

// SubmitRequest starts a workflow directly.
type SubmitRequest struct {
	Project    string
	Ref        string
	Parameters map[string]string
}

// TriggerJobRequest starts a job waiting for a person.
type TriggerJobRequest struct {
	Project    string
	WorkflowID string
	Job        string
	Parameters map[string]string
}
