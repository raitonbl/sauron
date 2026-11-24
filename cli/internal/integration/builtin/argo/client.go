package argo

import (
	"context"
	"io"
	"time"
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
	// Stop starts no new step, and its exit handlers run.
	Stop(ctx context.Context, workflow string) error
}

type Workflow struct {
	Metadata Metadata       `json:"metadata"`
	Spec     WorkflowSpec   `json:"spec"`
	Status   WorkflowStatus `json:"status"`
}

type Metadata struct {
	Name        string            `json:"name"`
	Annotations map[string]string `json:"annotations,omitempty"`
}

type WorkflowSpec struct {
	Templates []Template `json:"templates,omitempty"`
}

type WorkflowStatus struct {
	Phase      string          `json:"phase,omitempty"`
	StartedAt  *time.Time      `json:"startedAt,omitempty"`
	FinishedAt *time.Time      `json:"finishedAt,omitempty"`
	Nodes      map[string]Node `json:"nodes,omitempty"`
	// StoredTemplates are the templates a workflow from a template runs, by key.
	StoredTemplates map[string]Template `json:"storedTemplates,omitempty"`
	Outputs         *Outputs            `json:"outputs,omitempty"`
}

type Node struct {
	ID           string       `json:"id"`
	Name         string       `json:"name"`
	DisplayName  string       `json:"displayName"`
	Type         string       `json:"type"`
	Phase        string       `json:"phase,omitempty"`
	TemplateName string       `json:"templateName,omitempty"`
	TemplateRef  *TemplateRef `json:"templateRef,omitempty"`
	StartedAt    *time.Time   `json:"startedAt,omitempty"`
	FinishedAt   *time.Time   `json:"finishedAt,omitempty"`
	Children     []string     `json:"children,omitempty"`
	Outputs      *Outputs     `json:"outputs,omitempty"`
}

type TemplateRef struct {
	Name     string `json:"name"`
	Template string `json:"template"`
}

type Template struct {
	Name    string   `json:"name"`
	Suspend *Suspend `json:"suspend,omitempty"`
}

// With no duration, it waits to be resumed.
type Suspend struct {
	Duration string `json:"duration,omitempty"`
}

type Outputs struct {
	Artifacts []Artifact `json:"artifacts,omitempty"`
}

type Artifact struct {
	Name string `json:"name"`
}
