// Package gitlab is the built-in GitLab workflow adapter, compiled into the binary
// and run in process. It is the first adapter the roadmap proves the model on.
package gitlab

import (
	"context"
	"errors"
	"io"

	"github.com/delfimarime/hecate/cli/pkg/sdk/workflow"
)

// Type is the service type that selects this adapter in the CLI configuration.
const Type = "gitlab"

// errNotImplemented is what the skeleton answers until the adapter is written.
var errNotImplemented = errors.New("gitlab: not implemented")

type adapter struct {
	url string
}

// NewAdapter returns the GitLab adapter for the instance at url.
func NewAdapter(url string) workflow.Adapter {
	return &adapter{url: url}
}

func (a *adapter) Capabilities(context.Context) (workflow.Capabilities, error) {
	return workflow.Capabilities{}, errNotImplemented
}

func (a *adapter) Submit(context.Context, workflow.SubmitRequest) (*workflow.Workflow, error) {
	return nil, errNotImplemented
}

func (a *adapter) Workflow(context.Context, string, string) (*workflow.Workflow, error) {
	return nil, errNotImplemented
}

func (a *adapter) Jobs(context.Context, string, string) ([]workflow.Job, error) {
	return nil, errNotImplemented
}

func (a *adapter) TriggerJob(context.Context, workflow.TriggerJobRequest) error {
	return errNotImplemented
}

func (a *adapter) JobLog(context.Context, string, string, string) (io.ReadCloser, error) {
	return nil, errNotImplemented
}
