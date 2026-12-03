package argo

import (
	"context"
	"io"
)

// Its errors carry the "argo:" prefix.
type Client interface {
	Templates(ctx context.Context) ([]string, error)
	// parameters are "name=value".
	Submit(ctx context.Context, template string, parameters []string) (*Workflow, error)
	Workflow(ctx context.Context, name string) (*Workflow, error)
	Log(ctx context.Context, workflow, pod string, w io.Writer) error
	SetOutputs(ctx context.Context, workflow, node string, outputs map[string]string) error
	Resume(ctx context.Context, workflow, node string) error
	// Starts no new step, and its exit handlers run.
	Stop(ctx context.Context, workflow string) error
}
