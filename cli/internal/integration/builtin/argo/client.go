package argo

import (
	"context"
	"time"
)

// Client is what the engine needs from the Argo Server, in one namespace. Its errors
// carry the "argo:" prefix.
type Client interface {
	// Templates lists the names of the workflow templates.
	Templates(ctx context.Context) ([]string, error)
	// Submit submits a workflow from the workflow template, with parameters given as
	// "name=value".
	Submit(ctx context.Context, template string, parameters []string) (*Workflow, error)
	// Workflow reads the workflow name.
	Workflow(ctx context.Context, name string) (*Workflow, error)
	// Log reads the log of the main container of pod, in workflow.
	Log(ctx context.Context, workflow, pod string) (string, error)
	// SetOutputs supplies output parameters to the node of workflow, before it is
	// resumed.
	SetOutputs(ctx context.Context, workflow, node string, outputs map[string]string) error
	// Resume resumes the suspended node of workflow.
	Resume(ctx context.Context, workflow, node string) error
	// Stop stops workflow: no new step starts, and its exit handlers run.
	Stop(ctx context.Context, workflow string) error
}

// Workflow is an Argo workflow: the fields of the Argo Server's model the engine reads.
type Workflow struct {
	Metadata Metadata       `json:"metadata"`
	Spec     WorkflowSpec   `json:"spec"`
	Status   WorkflowStatus `json:"status"`
}

// Metadata names an object.
type Metadata struct {
	Name        string            `json:"name"`
	Annotations map[string]string `json:"annotations,omitempty"`
}

// WorkflowSpec holds the workflow's own templates.
type WorkflowSpec struct {
	Templates []Template `json:"templates,omitempty"`
}

// WorkflowStatus is where a workflow is.
type WorkflowStatus struct {
	Phase      string     `json:"phase,omitempty"`
	StartedAt  *time.Time `json:"startedAt,omitempty"`
	FinishedAt *time.Time `json:"finishedAt,omitempty"`
	// Nodes are the workflow's nodes, by ID.
	Nodes map[string]Node `json:"nodes,omitempty"`
	// StoredTemplates are the templates a workflow from a template runs, by key.
	StoredTemplates map[string]Template `json:"storedTemplates,omitempty"`
	Outputs         *Outputs            `json:"outputs,omitempty"`
}

// Node is one node of a workflow: a step, or a structure such as a step group.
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

// TemplateRef points a node at a template of a workflow template.
type TemplateRef struct {
	Name     string `json:"name"`
	Template string `json:"template"`
}

// Template is a workflow template's template: the engine reads only its suspend.
type Template struct {
	Name    string   `json:"name"`
	Suspend *Suspend `json:"suspend,omitempty"`
}

// Suspend is a suspend template: with no duration, it waits to be resumed.
type Suspend struct {
	Duration string `json:"duration,omitempty"`
}

// Outputs are what a workflow or a node produced.
type Outputs struct {
	Artifacts []Artifact `json:"artifacts,omitempty"`
}

// Artifact is an output artifact, by name.
type Artifact struct {
	Name string `json:"name"`
}
