package argo

import (
	"cmp"
	"context"
	"io"
	"regexp"
	"slices"
	"time"

	"github.com/delfimarime/sauron/cli/internal/integration/service"
	"github.com/delfimarime/sauron/cli/internal/integration/service/expect"
)

type source struct {
	e *Engine
}

func (s source) Run(ctx context.Context, name string) (expect.Run, error) {
	wf, err := s.e.client.Workflow(ctx, name)
	if err != nil {
		return expect.Run{}, err
	}
	return toRun(wf), nil
}

// A step's start is read from its template, so withStart changes nothing.
func (s source) Jobs(ctx context.Context, name string, _ bool) ([]expect.Job, error) {
	wf, err := s.e.client.Workflow(ctx, name)
	if err != nil {
		return nil, err
	}
	return toJobs(wf), nil
}

// Reads the last attempt of a step with retries. Argo reads it from the pod, so it is gone once
// the pod is cleaned up, unless the workflow archives logs.
func (s source) Log(ctx context.Context, name string, j expect.Job, w io.Writer) error {
	wf, err := s.e.client.Workflow(ctx, name)
	if err != nil {
		return err
	}
	n := wf.Status.Nodes[j.Key]
	if n.Type == nodeRetry && len(n.Children) > 0 {
		n = wf.Status.Nodes[n.Children[len(n.Children)-1]]
	}
	if n.Type != nodePod {
		return nil
	}
	return s.e.client.Log(ctx, wf.Metadata.Name, podName(wf, n), w)
}

func (source) Match(ref, name string) bool {
	return matchesRef(ref, name)
}

// member is a display name of a loop's member: `name(index:values)`.
var member = regexp.MustCompile(`^(.*)\(\d+:(.*)\)$`)

// A ref names a step, every member of a loop over it (`build` names `build(0:linux)`), or one
// member by its values (`build[linux]` names `build(0:linux)`).
func matchesRef(ref, name string) bool {
	if ref == name {
		return true
	}
	m := member.FindStringSubmatch(name)
	if m == nil {
		return false
	}
	base, values, ok := expect.ParseJobRef(ref)
	if !ok {
		return ref == m[1]
	}
	return base == m[1] && values == m[2]
}

// It is WAITING while one of its suspend steps waits for a user.
func toRun(wf *Workflow) expect.Run {
	st, err := toStatus(wf.Status.Phase, waitsForAUser(wf))
	r := expect.Run{Status: st, StatusErr: err}
	if st.IsFinal() {
		r.Duration = duration(wf.Status.StartedAt, wf.Status.FinishedAt)
	}
	return r
}

func waitsForAUser(wf *Workflow) bool {
	for _, n := range wf.Status.Nodes {
		if n.Type == nodeSuspend && n.Phase == "Running" {
			return true
		}
	}
	return false
}

// In the order they started. The attempts of a step with retries are the step itself.
func toJobs(wf *Workflow) []expect.Job {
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
		if isStep(n.Type) && !attempts[id] {
			jobs = append(jobs, toJob(wf, n))
		}
	}
	slices.SortFunc(jobs, func(a, b expect.Job) int {
		return cmp.Or(compareTimes(a.StartedAt, b.StartedAt), cmp.Compare(a.Name, b.Name))
	})
	return jobs
}

// A suspend step with no duration starts MANUAL, and is WAITING while it runs; other steps start AUTO.
func toJob(wf *Workflow, n Node) expect.Job {
	st, err := toStatus(n.Phase, n.Type == nodeSuspend)
	j := expect.Job{
		Key:        n.ID,
		Name:       n.DisplayName,
		Status:     st,
		StatusErr:  err,
		Start:      startMode(wf, n),
		StartedAt:  n.StartedAt,
		FinishedAt: n.FinishedAt,
	}
	if st.IsFinal() {
		j.Duration = duration(n.StartedAt, n.FinishedAt)
	}
	return j
}

// It is not known when the template cannot be found.
func startMode(wf *Workflow, n Node) service.StartMode {
	if n.Type != nodeSuspend {
		return service.StartAuto
	}
	t, ok := template(wf, templateName(n))
	switch {
	case !ok:
		return ""
	case t.Suspend != nil && t.Suspend.Duration == "":
		return service.StartManual
	default:
		return service.StartAuto
	}
}

func templateName(n Node) string {
	if n.TemplateRef != nil {
		return n.TemplateRef.Template
	}
	return n.TemplateName
}

// template finds the template name among the workflow's own and those it stored from
// its workflow template.
func template(wf *Workflow, name string) (Template, bool) {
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

// Zero when either of started and finished is unknown.
func duration(started, finished *time.Time) time.Duration {
	if started == nil || finished == nil {
		return 0
	}
	return finished.Sub(*started)
}

// A missing time is ordered last.
func compareTimes(a, b *time.Time) int {
	switch {
	case a == nil && b == nil:
		return 0
	case a == nil:
		return 1
	case b == nil:
		return -1
	default:
		return a.Compare(*b)
	}
}

// A WAITING step on Argo is a suspend with no duration. The variables become the step's output
// parameters first.
func (s source) Trigger(ctx context.Context, name string, jobs []expect.Job, variables []service.Variable) error {
	outputs := make(map[string]string, len(variables))
	for _, p := range variables {
		outputs[p.Name] = p.Value
	}
	for _, j := range jobs {
		if len(outputs) > 0 {
			if err := s.e.client.SetOutputs(ctx, name, j.Key, outputs); err != nil {
				return err
			}
		}
		if err := s.e.client.Resume(ctx, name, j.Key); err != nil {
			return err
		}
	}
	return nil
}
