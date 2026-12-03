// Package gitlab is the built-in GitLab provider: a Repository and CI on a GitLab project.
package gitlab

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	gl "gitlab.com/gitlab-org/api/client-go"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/expect"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/lifecycle"
)

const providerName = "gitlab"

var (
	errNoProject   = errors.New(providerName + ": no project: the scenario needs `Given the project …` first")
	errUnsupported = errors.New(providerName + ": not supported")
)

// The limit of Go's default redirect policy.
const maxRedirects = 10

// The token, of each kind client-go sends, and the Referer, which names the API path.
var headersDroppedOffHost = []string{"Private-Token", "Job-Token", "Authorization", "Referer"}

// Shares hc's transport. Go drops Authorization on a redirect to another domain, but not
// PRIVATE-TOKEN, and GitLab redirects an artifact's download to its object storage: the redirect policy
// drops the token off the host it was sent to.
func NewTokenSafeHTTPClient(hc *http.Client) *http.Client {
	c := *hc
	next := hc.CheckRedirect
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if origin := via[0].URL; req.URL.Scheme != origin.Scheme || !strings.EqualFold(req.URL.Host, origin.Host) {
			for _, h := range headersDroppedOffHost {
				req.Header.Del(h)
			}
		}
		if next != nil {
			return next(req, via)
		}
		if len(via) >= maxRedirects {
			return fmt.Errorf(providerName+": stopped after %d redirects", maxRedirects)
		}
		return nil
	}
	return &c
}

type Repository struct {
	*lifecycle.Worktree

	client *gl.Client
	state  *state
}

// Shares the embedded Repository's worktree, client and state.
type CI struct {
	*Repository
	expect.Expectations[int64]
	*lifecycle.RunTracker[int64, runQuery]
}

func NewRepository(client *gl.Client, shared service.RepositoryState) *Repository {
	r := &Repository{client: client, state: &state{}}
	r.Worktree = lifecycle.NewWorktree(providerName, worktreeHost{r}, shared)
	return r
}

// Undoes what the scenario created, the last first: cancels pipelines still running, deletes its
// branches, and closes its merge requests when opts asks. The CI shares it.
func (r *Repository) Cleanup(ctx context.Context, opts lifecycle.UndoOptions) error {
	return r.state.undo.Run(ctx, opts)
}

func NewCI(client *gl.Client, shared service.CIState, opts ...expect.Option) *CI {
	c := &CI{Repository: NewRepository(client, shared)}
	c.RunTracker = lifecycle.NewRunTrackerWithFinder[int64, runQuery](providerName, runFinder{c}, shared)
	c.Expectations = expect.New[int64](providerName, c.RunTracker, runSource{c}, shared, opts...)
	return c
}
