package argo

import (
	"cmp"
	"context"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/delfimarime/hecate/cli/internal/kit/expect"
	"github.com/delfimarime/hecate/cli/internal/workflow"
)

// source reads the scenario's workflow from Argo, for expect.Expectations.
type source struct {
	e *Engine
}

func (s source) Require() error {
	return s.e.Require()
}

func (s source) Run(ctx context.Context) (expect.Run, error) {
	wf, err := s.e.workflow(ctx)
	if err != nil {
		return expect.Run{}, err //nolint:wrapcheck // the client's own error, already prefixed
	}
	return toRun(wf), nil
}

// Jobs reads the workflow's steps. A step's start is read from its template, so
// withStart changes nothing.
func (s source) Jobs(ctx context.Context, _ bool) ([]expect.Job, error) {
	wf, err := s.e.workflow(ctx)
	if err != nil {
		return nil, err //nolint:wrapcheck // the client's own error, already prefixed
	}
	return toJobs(wf), nil
}

// Log reads the log of the step's pod; of its last attempt, for a step with retries.
// Argo reads it from the pod, so it is gone once the pod is cleaned up, unless the
// workflow archives logs.
func (s source) Log(ctx context.Context, j expect.Job) (string, error) {
	wf, err := s.e.workflow(ctx)
	if err != nil {
		return "", err //nolint:wrapcheck // the client's own error, already prefixed
	}
	n := wf.Status.Nodes[j.Key]
	if n.Type == nodeRetry && len(n.Children) > 0 {
		n = wf.Status.Nodes[n.Children[len(n.Children)-1]]
	}
	if n.Type != nodePod {
		return "", nil
	}
	return s.e.client.Log(ctx, wf.Metadata.Name, podName(wf, n)) //nolint:wrapcheck // the client's own error, already prefixed
}

func (source) Match(ref, name string) bool {
	return matchesRef(ref, name)
}

// member is a display name of a loop's member: `name(index:values)`.
var member = regexp.MustCompile(`^(.*)\(\d+:(.*)\)$`)

// matchesRef reports whether the step display name is the job ref names. A ref names
// a step, every member of a loop over it (`build` names `build(0:linux)`), or one
// member by its values (`build[linux]` names `build(0:linux)`).
func matchesRef(ref, name string) bool {
	if ref == name {
		return true
	}
	m := member.FindStringSubmatch(name)
	if m == nil {
		return false
	}
	base, values, ok := strings.Cut(ref, "[")
	if !ok {
		return ref == m[1]
	}
	return base == m[1] && strings.TrimSuffix(values, "]") == m[2]
}

// toRun returns the model's view of the workflow. It is WAITING while one of its
// suspend steps waits for a user.
func toRun(wf *Workflow) expect.Run {
	st, err := toStatus(wf.Status.Phase, waitsForAUser(wf))
	r := expect.Run{Status: st, StatusErr: err}
	if st.IsFinal() {
		r.Duration = duration(wf.Status.StartedAt, wf.Status.FinishedAt)
	}
	return r
}

// waitsForAUser reports whether a suspend step of wf is running.
func waitsForAUser(wf *Workflow) bool {
	for _, n := range wf.Status.Nodes {
		if n.Type == nodeSuspend && n.Phase == "Running" {
			return true
		}
	}
	return false
}

// toJobs returns the workflow's steps, in the order they started. The attempts of a
// step with retries are the step itself.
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

// toJob returns the model's view of a step. A suspend step with no duration starts
// MANUAL, and is WAITING while it runs; other steps start AUTO.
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

// startMode is how the step n starts: MANUAL for a suspend template with no duration.
// It is not known when the template cannot be found.
func startMode(wf *Workflow, n Node) workflow.StartMode {
	if n.Type != nodeSuspend {
		return workflow.StartAuto
	}
	t, ok := template(wf, templateName(n))
	switch {
	case !ok:
		return ""
	case t.Suspend != nil && t.Suspend.Duration == "":
		return workflow.StartManual
	default:
		return workflow.StartAuto
	}
}

// templateName is the name of the template the node runs.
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

// duration is how long from started to finished; zero when either is unknown.
func duration(started, finished *time.Time) time.Duration {
	if started == nil || finished == nil {
		return 0
	}
	return finished.Sub(*started)
}

// compareTimes orders times, a missing one last.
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

// workflow reads the workflow the expectations refer to.
func (e *Engine) workflow(ctx context.Context) (*Workflow, error) {
	name, err := e.Current(ctx)
	if err != nil {
		return nil, err //nolint:wrapcheck // the tracker's own error, already prefixed
	}
	return e.client.Workflow(ctx, name) //nolint:wrapcheck // the client's own error, already prefixed
}

// Trigger resumes every suspend step: a WAITING step on Argo is a suspend with no
// duration. The variables become the step's output parameters first.
func (s source) Trigger(ctx context.Context, jobs []expect.Job, variables []workflow.Variable) error {
	name, _ := s.e.Known()
	outputs := make(map[string]string, len(variables))
	for _, p := range variables {
		outputs[p.Name] = p.Value
	}
	for _, j := range jobs {
		if len(outputs) > 0 {
			if err := s.e.client.SetOutputs(ctx, name, j.Key, outputs); err != nil {
				return err //nolint:wrapcheck // the client's own error, already prefixed
			}
		}
		if err := s.e.client.Resume(ctx, name, j.Key); err != nil {
			return err //nolint:wrapcheck // the client's own error, already prefixed
		}
	}
	return nil
}
