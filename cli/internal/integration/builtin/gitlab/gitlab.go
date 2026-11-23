// Package gitlab is the built-in GitLab provider: a Repository on a GitLab project
// and CI, the GitLab CI of `$ref: repository`.
package gitlab

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	gl "gitlab.com/gitlab-org/api/client-go"

	"github.com/delfimarime/sauron/cli/internal/integration/service"
	"github.com/delfimarime/sauron/cli/internal/integration/service/expect"
	"github.com/delfimarime/sauron/cli/internal/integration/service/lifecycle"
)

var (
	// ErrNoProject is returned by a sentence that needs the project before the
	// scenario named it.
	ErrNoProject = errors.New("gitlab: no project: the scenario needs `Given the project …` first")
	// ErrUnsupported is returned by a sentence GitLab cannot carry out.
	ErrUnsupported = errors.New("gitlab: not supported")
)

// maxRedirects is the limit of Go's default redirect policy.
const maxRedirects = 10

// offHost are the headers a redirect off GitLab drops: the token, of each kind client-go
// sends, and the Referer, which names the API path.
var offHost = []string{"Private-Token", "Job-Token", "Authorization", "Referer"}

// NewHTTPClient is hc, its transport shared, with a redirect policy that keeps GitLab's
// token where the request was sent. Go drops Authorization on a redirect to another
// domain, but not PRIVATE-TOKEN, and GitLab redirects an artifact's download to its object
// storage.
func NewHTTPClient(hc *http.Client) *http.Client {
	c := *hc
	next := hc.CheckRedirect
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if origin := via[0].URL; req.URL.Scheme != origin.Scheme || !strings.EqualFold(req.URL.Host, origin.Host) {
			for _, h := range offHost {
				req.Header.Del(h)
			}
		}
		if next != nil {
			return next(req, via)
		}
		if len(via) >= maxRedirects {
			return fmt.Errorf("gitlab: stopped after %d redirects", maxRedirects)
		}
		return nil
	}
	return &c
}

type Repository struct {
	*lifecycle.Worktree

	client *gl.Client
	state  *State
}

// CI embeds the scenario's *Repository, so the CI and the repository share the
// worktree, the client and the provider's state.
type CI struct {
	*Repository
	expect.Expectations[int64]
	*lifecycle.Runs[int64, search]
}

func NewRepository(client *gl.Client, shared service.RepositoryState) *Repository {
	r := &Repository{client: client, state: &State{}}
	r.Worktree = lifecycle.NewWorktree(host{r}, shared, lifecycle.WorktreeConfig{Prefix: "gitlab"})
	return r
}

// Cleanup undoes what the scenario created, the last first: it cancels the pipelines
// still running and deletes the branches it created, and closes the merge requests it
// opened when opts asks for it. The CI shares it, with the repository's state.
func (r *Repository) Cleanup(ctx context.Context, opts lifecycle.UndoOptions) error {
	return r.state.undo.Run(ctx, opts)
}

func NewCI(client *gl.Client, shared service.CIState) *CI {
	c := &CI{Repository: NewRepository(client, shared)}
	c.Runs = lifecycle.NewRunsWithFinder[int64, search](finder{c}, shared, lifecycle.RunsConfig{Prefix: "gitlab"})
	c.Expectations = expect.New[int64]("gitlab", c.Runs, source{c})
	return c
}
