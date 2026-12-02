package argo

import (
	"context"
	"io"
	"regexp"
	"time"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/expect"
)

type runSource struct {
	e *Engine
}

func (s runSource) Run(ctx context.Context, name string) (expect.Run, error) {
	wf, err := s.e.client.Workflow(ctx, name)
	if err != nil {
		return expect.Run{}, err
	}
	return wf.toRun(), nil
}

// A step's start is read from its template, so withStart changes nothing.
func (s runSource) Jobs(ctx context.Context, name string, _ bool) ([]expect.Job, error) {
	wf, err := s.e.client.Workflow(ctx, name)
	if err != nil {
		return nil, err
	}
	return wf.toJobs(), nil
}

// Reads the last attempt of a step with retries. Argo reads it from the pod, so it is gone once
// the pod is cleaned up, unless the workflow archives logs.
func (s runSource) Log(ctx context.Context, name string, j expect.Job, w io.Writer) error {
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
	return s.e.client.Log(ctx, wf.Metadata.Name, wf.podName(n), w)
}

func (s runSource) Match(ref, name string) bool {
	return s.matchesRef(ref, name)
}

// Matches the display name of a loop's member: `name(index:values)`.
var loopMemberName = regexp.MustCompile(`^(.*)\(\d+:(.*)\)$`)

// A ref names a step, every member of a loop over it (`build` names `build(0:linux)`), or one
// member by its values (`build[linux]` names `build(0:linux)`).
func (s runSource) matchesRef(ref, name string) bool {
	if ref == name {
		return true
	}
	m := loopMemberName.FindStringSubmatch(name)
	if m == nil {
		return false
	}
	r := expect.ParseJobRef(ref)
	if !r.IsMatrixMember {
		return ref == m[1]
	}
	return r.Name == m[1] && r.MatrixValues == m[2]
}

// Zero when either of started and finished is unknown.
func (wf *Workflow) duration(started, finished *time.Time) time.Duration {
	if started == nil || finished == nil {
		return 0
	}
	return finished.Sub(*started)
}

// A missing time is ordered last.
func (wf *Workflow) compareTimes(a, b *time.Time) int {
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
func (s runSource) Trigger(ctx context.Context, name string, jobs []expect.Job, variables []service.Variable) error {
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
