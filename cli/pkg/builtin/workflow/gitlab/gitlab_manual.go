package gitlab

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	gl "gitlab.com/gitlab-org/api/client-go"
)

// ErrGraphQL is returned when GitLab answers a GraphQL query with errors.
var ErrGraphQL = errors.New("gitlab: GraphQL query failed")

// manualJobsQuery asks GitLab's GraphQL API which jobs of a pipeline are manual. REST
// cannot tell once a manual job has been triggered: its status moves on and nothing
// else marks it. GraphQL's manualJob keeps saying so.
const manualJobsQuery = `query($project: ID!, $pipeline: ID!) {
  project(fullPath: $project) {
    pipeline(iid: $pipeline) {
      jobs(retried: false) { nodes { name manualJob } }
    }
  }
}`

type manualJobsResponse struct {
	Data struct {
		Project *struct {
			Pipeline *struct {
				Jobs struct {
					Nodes []struct {
						Name      string `json:"name"`
						ManualJob bool   `json:"manualJob"`
					} `json:"nodes"`
				} `json:"jobs"`
			} `json:"pipeline"`
		} `json:"project"`
	} `json:"data"`
	Errors []struct {
		Message string `json:"message"`
	} `json:"errors"`
}

// manualJobs returns, for each job of the pipeline with the given IID, whether it is
// manual.
func (a *GitlabAPI) manualJobs(ctx context.Context, project *gl.Project, pipelineIID int64) (map[string]bool, error) {
	var resp manualJobsResponse
	query := gl.GraphQLQuery{
		Query:     manualJobsQuery,
		Variables: map[string]any{"project": project.PathWithNamespace, "pipeline": strconv.FormatInt(pipelineIID, 10)},
	}
	if _, err := a.client.GraphQL.Do(query, &resp, gl.WithContext(ctx)); err != nil {
		return nil, fmt.Errorf("gitlab: manual jobs of pipeline #%d: %w", pipelineIID, err)
	}
	if len(resp.Errors) > 0 {
		msgs := make([]string, 0, len(resp.Errors))
		for _, e := range resp.Errors {
			msgs = append(msgs, e.Message)
		}
		return nil, fmt.Errorf("%w: manual jobs of pipeline #%d: %s", ErrGraphQL, pipelineIID, strings.Join(msgs, "; "))
	}
	if resp.Data.Project == nil || resp.Data.Project.Pipeline == nil {
		return nil, fmt.Errorf("gitlab: manual jobs of pipeline #%d: %w", pipelineIID, gl.ErrNotFound)
	}
	manual := make(map[string]bool, len(resp.Data.Project.Pipeline.Jobs.Nodes))
	for _, n := range resp.Data.Project.Pipeline.Jobs.Nodes {
		manual[n.Name] = n.ManualJob
	}
	return manual, nil
}
