package argo

import (
	"cmp"
	"context"
	"fmt"
	"hash/fnv"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/raitonbl/sauron/cli/internal/integration/service"
	"github.com/raitonbl/sauron/cli/internal/integration/service/expect"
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

// It is WAITING while one of its suspend steps waits for a user.
func (wf *Workflow) toRun() expect.Run {
	st, err := toStatus(wf.Status.Phase, wf.waitsForAUser())
	r := expect.Run{Status: st, StatusErr: err}
	if st.IsFinal() {
		r.Duration = wf.duration(wf.Status.StartedAt, wf.Status.FinishedAt)
	}
	return r
}

func (wf *Workflow) waitsForAUser() bool {
	for _, n := range wf.Status.Nodes {
		if n.Type == nodeSuspend && n.Phase == "Running" {
			return true
		}
	}
	return false
}

// In the order they started. The attempts of a step with retries are the step itself.
func (wf *Workflow) toJobs() []expect.Job {
	attempts := map[string]bool{}
	for _, n := range wf.Status.Nodes {
		if n.Type == nodeRetry {
			for _, c := range n.Children {
				attempts[c] = true
			}
		}
	}
	var jobs []expect.Job
	for id, n := range wf.Status.Nodes {
		if wf.isStep(n.Type) && !attempts[id] {
			jobs = append(jobs, wf.toJob(n))
		}
	}
	slices.SortFunc(jobs, func(a, b expect.Job) int {
		return cmp.Or(wf.compareTimes(a.StartedAt, b.StartedAt), cmp.Compare(a.Name, b.Name))
	})
	return jobs
}

// A suspend step with no duration starts MANUAL, and is WAITING while it runs; other steps start AUTO.
func (wf *Workflow) toJob(n Node) expect.Job {
	st, err := toStatus(n.Phase, n.Type == nodeSuspend)
	j := expect.Job{
		Key:        n.ID,
		Name:       n.DisplayName,
		Status:     st,
		StatusErr:  err,
		Start:      wf.startMode(n),
		StartedAt:  n.StartedAt,
		FinishedAt: n.FinishedAt,
	}
	if st.IsFinal() {
		j.Duration = wf.duration(n.StartedAt, n.FinishedAt)
	}
	return j
}

// It is not known when the template cannot be found.
func (wf *Workflow) startMode(n Node) service.StartMode {
	if n.Type != nodeSuspend {
		return service.StartAuto
	}
	t, ok := wf.template(n.templateName())
	switch {
	case !ok:
		return ""
	case t.Suspend != nil && t.Suspend.Duration == "":
		return service.StartManual
	default:
		return service.StartAuto
	}
}

// template finds the template name among the workflow's own and those it stored from
// its workflow template.
func (wf *Workflow) template(name string) (Template, bool) {
	for _, t := range wf.Spec.Templates {
		if t.Name == name {
			return t, true
		}
	}
	for _, t := range wf.Status.StoredTemplates {
		if t.Name == name {
			return t, true
		}
	}
	return Template{}, false
}

// The pod name format a workflow records in this annotation; v2 when it is missing.
const (
	annotationPodNameFormat = "workflows.argoproj.io/pod-name-format"
	podNameV1               = "v1"
	// maxPodNamePrefix keeps a pod name, its prefix, a dash and a hash, within the 253
	// characters of a Kubernetes name.
	maxPodNamePrefix = 253 - 10 - 1
)

// podName is the name of the pod Argo runs node n of wf in, as Argo names it: the
// node's ID in the v1 format; in v2, the workflow and template names and a hash of
// the node's name.
func (wf *Workflow) podName(n Node) string {
	if wf.Metadata.Annotations[annotationPodNameFormat] == podNameV1 {
		return n.ID
	}
	name := wf.Metadata.Name
	if n.Name == name {
		return name
	}
	prefix := name
	if !strings.Contains(n.Name, ".inline") {
		prefix = name + "-" + n.templateName()
	}
	if len(prefix) > maxPodNamePrefix {
		prefix = prefix[:maxPodNamePrefix]
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(n.Name))
	return fmt.Sprintf("%s-%d", prefix, h.Sum32())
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

func (n Node) templateName() string {
	if n.TemplateRef != nil {
		return n.TemplateRef.Template
	}
	return n.TemplateName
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

func (o *Outputs) artifactNames() []string {
	if o == nil {
		return nil
	}
	names := make([]string, 0, len(o.Artifacts))
	for _, a := range o.Artifacts {
		names = append(names, a.Name)
	}
	return names
}

type Artifact struct {
	Name string `json:"name"`
}
