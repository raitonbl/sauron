package gitlab

import (
	"context"
	"fmt"
	"time"

	gl "gitlab.com/gitlab-org/api/client-go"

	"github.com/raitonbl/sauron/plugin-sdk/step"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/lifecycle"
)

const (
	sourcePush         = "push"
	sourceMergeRequest = "merge_request_event"
)

// A push is found by its commit, which the scenario made, so the match is unique. A merge request
// event is found among the merge request's own pipelines, by event type and a creation time after the
// event.
type runQuery struct {
	// The commit a push made; empty for a merge request action.
	sha          string
	mergeRequest int64
	// GitLab's time of the action: the merge request's or the commit's creation, so the local clock
	// never matters.
	after time.Time
}

// On GitLab, a workflow is a pipeline, and `using workflow` matches the pipeline's name, which
// `workflow:name` sets in .gitlab-ci.yml.
type runFinder struct {
	e *CI
}

func (f runFinder) Require() error {
	_, err := f.e.state.requireProject()
	return err
}

func (runFinder) QueryFor(ref step.GitRef) runQuery {
	if ref.Event == step.EventMergeRequest {
		return runQuery{mergeRequest: ref.MergeRequest.ID, after: ref.At}
	}
	return runQuery{sha: ref.SHA}
}

func (f runFinder) Find(ctx context.Context, t runQuery) ([]lifecycle.RunCandidate[int64], error) {
	pid := f.e.state.project.ID
	var pipelines []*gl.PipelineInfo
	if t.sha != "" {
		opts := &gl.ListProjectPipelinesOptions{SHA: new(t.sha), Source: new(sourcePush)}
		found, err := gl.ScanAndCollect(func(p gl.PaginationOptionFunc) ([]*gl.PipelineInfo, *gl.Response, error) {
			return f.e.client.Pipelines.ListProjectPipelines(pid, opts, gl.WithContext(ctx), p)
		})
		if err != nil {
			return nil, fmt.Errorf(providerName+": pipelines of commit %s: %w", t.sha, err)
		}
		pipelines = found
	} else {
		found, err := f.mergeRequestPipelines(ctx, t)
		if err != nil {
			return nil, err
		}
		for _, p := range found {
			// Checked again: GitLab before 17.11 ignores created_after.
			if p.Source == sourceMergeRequest && p.CreatedAt != nil && !p.CreatedAt.Before(t.after) {
				pipelines = append(pipelines, p)
			}
		}
	}
	out := make([]lifecycle.RunCandidate[int64], 0, len(pipelines))
	for _, p := range pipelines {
		out = append(out, lifecycle.RunCandidate[int64]{ID: p.ID, Name: p.Name, URL: p.WebURL, IID: p.IID})
	}
	return out, nil
}

// A merge request's pipelines run on its head ref (detached) or its merge ref (merged results); one
// pipeline can be listed on both, so they are merged by ID.
func (f runFinder) mergeRequestPipelines(ctx context.Context, t runQuery) ([]*gl.PipelineInfo, error) {
	pid := f.e.state.project.ID
	var out []*gl.PipelineInfo
	seen := make(map[int64]bool)
	for _, ref := range []string{"head", "merge"} {
		opts := &gl.ListProjectPipelinesOptions{
			Ref:          new(fmt.Sprintf("refs/merge-requests/%d/%s", t.mergeRequest, ref)),
			Source:       new(sourceMergeRequest),
			CreatedAfter: new(t.after),
		}
		found, err := gl.ScanAndCollect(func(p gl.PaginationOptionFunc) ([]*gl.PipelineInfo, *gl.Response, error) {
			return f.e.client.Pipelines.ListProjectPipelines(pid, opts, gl.WithContext(ctx), p)
		})
		if err != nil {
			return nil, fmt.Errorf(providerName+": pipelines of merge request !%d: %w", t.mergeRequest, err)
		}
		for _, p := range found {
			if !seen[p.ID] {
				seen[p.ID] = true
				out = append(out, p)
			}
		}
	}
	return out, nil
}

// Makes cleanup cancel pipeline id, unless it has finished by then.
func (f runFinder) Record(id int64) {
	project := f.e.state.project.ID
	f.e.state.undo.Push(func(ctx context.Context) error {
		p, _, err := f.e.client.Pipelines.GetPipeline(project, id, gl.WithContext(ctx))
		if err != nil {
			return fmt.Errorf(providerName+": cancel pipeline %d: %w", id, err)
		}
		if st, err := toStatus(p.Status); err == nil && st.IsFinal() {
			return nil
		}
		if _, _, err := f.e.client.Pipelines.CancelPipelineBuild(project, id, gl.WithContext(ctx)); err != nil {
			return fmt.Errorf(providerName+": cancel pipeline %d: %w", id, err)
		}
		return nil
	})
}
