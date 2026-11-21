package gitlab

import (
	"context"
	"fmt"
	"time"

	gl "gitlab.com/gitlab-org/api/client-go"

	"github.com/delfimarime/hecate/cli/pkg/sdk/kit/common/runs"
	"github.com/delfimarime/hecate/cli/pkg/sdk/workflow"
)

// GitLab's names for the events that start a pipeline.
const (
	sourcePush         = "push"
	sourceMergeRequest = "merge_request_event"
)

// trigger is how to find the pipeline a Git event caused. A push is found by its
// commit, which the scenario made, so the match is unique. A merge request event is
// found among the merge request's own pipelines, by event type and a creation time
// after the event.
type trigger struct {
	// sha is the commit a push made; empty for a merge request action.
	sha string
	// mergeRequest is the IID of the merge request whose pipeline is expected.
	mergeRequest int64
	// after is GitLab's time of the action: the merge request's or the commit's
	// creation, so the local clock never matters.
	after time.Time
}

// finder finds the pipelines a Git event caused, for the engine's runs.Tracker. On
// GitLab, a workflow is a pipeline, and `using workflow` matches the pipeline's name,
// which `workflow:name` sets in .gitlab-ci.yml.
type finder struct {
	e *Engine
}

func (f finder) Require() error {
	if f.e.state.project == nil {
		return ErrNoProject
	}
	return nil
}

func (finder) Trigger(ref workflow.GitRef) trigger {
	if ref.Event == workflow.EventMergeRequest {
		return trigger{mergeRequest: ref.MergeRequest, after: ref.At}
	}
	return trigger{sha: ref.SHA}
}

// Find lists the pipelines the action of t may have caused: the push pipelines of its
// commit, or the merge request pipelines created since it.
func (f finder) Find(ctx context.Context, t trigger) ([]runs.Run[int64], error) {
	pid := f.e.state.project.ID
	var pipelines []*gl.PipelineInfo
	if t.sha != "" {
		opts := &gl.ListProjectPipelinesOptions{SHA: new(t.sha), Source: new(sourcePush)}
		found, _, err := f.e.client.Pipelines.ListProjectPipelines(pid, opts, gl.WithContext(ctx))
		if err != nil {
			return nil, fmt.Errorf("gitlab: pipelines of commit %s: %w", t.sha, err)
		}
		pipelines = found
	} else {
		found, _, err := f.e.client.MergeRequests.ListMergeRequestPipelines(pid, t.mergeRequest, gl.WithContext(ctx))
		if err != nil {
			return nil, fmt.Errorf("gitlab: pipelines of merge request !%d: %w", t.mergeRequest, err)
		}
		for _, p := range found {
			if p.Source == sourceMergeRequest && p.CreatedAt != nil && !p.CreatedAt.Before(t.after) {
				pipelines = append(pipelines, p)
			}
		}
	}
	out := make([]runs.Run[int64], 0, len(pipelines))
	for _, p := range pipelines {
		out = append(out, runs.Run[int64]{ID: p.ID, Name: p.Name})
	}
	return out, nil
}

func (f finder) Record(id int64) {
	f.e.state.withResource(Resource{Kind: KindPipeline, Project: f.e.state.project.ID, ID: id})
}
