package builtin

import (
	"fmt"
	"net/http"
	"strings"

	gh "github.com/google/go-github/v93/github"
	gl "gitlab.com/gitlab-org/api/client-go"
	"go.uber.org/fx"

	"github.com/delfimarime/hecate/cli/internal/app/config"
	"github.com/delfimarime/hecate/cli/internal/integration/builtin/argo"
	"github.com/delfimarime/hecate/cli/internal/integration/builtin/github"
	"github.com/delfimarime/hecate/cli/internal/integration/builtin/gitlab"
	"github.com/delfimarime/hecate/cli/pkg/plugin"
	"github.com/delfimarime/hecate/cli/pkg/workflow"
)

type DriverFactory func(plugin.CIState) (Driver, error)

// Driver is what a scenario drives: its repository and its engine, one value. The
// split stays in pkg/workflow, for the providers; only integration sees them combined.
type Driver interface {
	workflow.Engine
	workflow.Repository
}

// simpleDriverImplementation drives the repository and an engine that is not its own CI.
type simpleDriverImplementation struct {
	workflow.Engine
	workflow.Repository
}

func newDriverFactory(
	cfg config.Configuration,
	clients struct {
		fx.In
		Argo   argo.Client `optional:"true"`
		GitHub *gh.Client  `optional:"true"`
		GitLab *gl.Client  `optional:"true"`
	},
) (DriverFactory, error) {
	var repository func(plugin.CIState) workflow.Repository
	var ci func(plugin.CIState) Driver
	switch kind := cfg.Repository.Kind; {
	case kind == config.KindGitLab && clients.GitLab != nil:
		repository = func(s plugin.CIState) workflow.Repository { return gitlab.NewRepository(clients.GitLab, s) }
		ci = func(s plugin.CIState) Driver { return gitlab.NewCI(clients.GitLab, s) }
	case kind == config.KindGitHub && clients.GitHub != nil:
		repository = func(s plugin.CIState) workflow.Repository { return github.NewRepository(clients.GitHub, s) }
		ci = func(s plugin.CIState) Driver { return github.NewCI(clients.GitHub, s) }
	case kind == "":
		return nil, ErrNoRepository
	default:
		return nil, fmt.Errorf("builtin: the repository is %s but there is no %s client", kind, kind)
	}

	e, ok := cfg.Engine()
	if !ok || e.IsRepository() {
		return func(s plugin.CIState) (Driver, error) { return ci(s), nil }, nil
	}
	if e.Kind != config.KindArgoWorkflows {
		return nil, fmt.Errorf("builtin: engine %q: unknown kind %q", cfg.EngineName, e.Kind)
	}

	return func(s plugin.CIState) (Driver, error) {
		return simpleDriverImplementation{
			Repository: repository(s),
			Engine:     argo.NewEngine(clients.Argo, s, e.RefParameter, strings.TrimSuffix(e.URL, "/")+"/workflows/"+e.Namespace+"/"),
		}, nil
	}, nil
}

func newArgoClient(
	hc *http.Client,
	cfg config.Configuration,
) (struct {
	fx.Out
	Client argo.Client
}, error) {
	e, ok := cfg.Engine()
	if !ok || e.IsRepository() || e.Kind != config.KindArgoWorkflows {
		return struct {
			fx.Out
			Client argo.Client
		}{}, nil
	}
	client, err := argo.NewHTTPClient(e.URL, e.Namespace, e.Token, hc)
	if err != nil {
		return struct {
			fx.Out
			Client argo.Client
		}{}, fmt.Errorf("builtin: engine %q: %w", cfg.EngineName, err)
	}
	return struct {
		fx.Out
		Client argo.Client
	}{Client: client}, nil
}
