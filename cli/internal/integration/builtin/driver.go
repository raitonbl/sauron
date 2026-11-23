package builtin

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/integration/builtin/argo"
	"github.com/delfimarime/sauron/cli/internal/integration/builtin/github"
	"github.com/delfimarime/sauron/cli/internal/integration/builtin/gitlab"
	"github.com/delfimarime/sauron/cli/internal/integration/service"
	"github.com/delfimarime/sauron/cli/internal/integration/service/lifecycle"
)

type DriverFactory func(service.CIState) (Driver, error)

// Driver is what a scenario drives: its repository and its engine, one value. The
// split stays in integration/service, for the providers; only integration sees them combined.
type Driver interface {
	service.Engine
	service.Repository
	service.ArtifactSource
	// Cleanup undoes what the scenario created on the services, the last first. Branches
	// and runs are always undone; the merge requests only when opts asks for them. An
	// undo that fails does not stop the others; their errors are joined.
	Cleanup(ctx context.Context, opts lifecycle.UndoOptions) error
}

// cleanableRepository is a provider's Repository, which undoes what it created.
type cleanableRepository interface {
	service.Repository
	Cleanup(ctx context.Context, opts lifecycle.UndoOptions) error
}

// cleanableEngine is a provider's Engine, which undoes what it created.
type cleanableEngine interface {
	service.Engine
	service.ArtifactSource
	Cleanup(ctx context.Context, opts lifecycle.UndoOptions) error
}

// simpleDriverImplementation drives the repository and an engine that is not its own CI.
type simpleDriverImplementation struct {
	cleanableEngine
	cleanableRepository
}

// Cleanup undoes the engine's runs, then the repository's branches and merge requests
// they ran on.
func (d simpleDriverImplementation) Cleanup(ctx context.Context, opts lifecycle.UndoOptions) error {
	return errors.Join(d.cleanableEngine.Cleanup(ctx, opts), d.cleanableRepository.Cleanup(ctx, opts))
}

func newDriverFactory(cfg config.Configuration, hc *http.Client) (DriverFactory, error) {
	var repository func(service.CIState) cleanableRepository
	var ci func(service.CIState) Driver
	switch cfg.Repository.Kind {
	case config.KindGitLab:
		client, err := newGitlabClient(cfg, hc)
		if err != nil {
			return nil, err
		}
		repository = func(s service.CIState) cleanableRepository { return gitlab.NewRepository(client, s) }
		ci = func(s service.CIState) Driver { return gitlab.NewCI(client, s) }
	case config.KindGitHub:
		client, err := newGithubClient(cfg, hc)
		if err != nil {
			return nil, err
		}
		repository = func(s service.CIState) cleanableRepository { return github.NewRepository(client, s) }
		ci = func(s service.CIState) Driver { return github.NewCI(client, hc, s) }
	case "":
		return nil, ErrNoRepository
	default:
		return nil, fmt.Errorf("builtin: repository: unknown kind %q", cfg.Repository.Kind)
	}

	e, ok := cfg.Engine()
	if !ok || e.IsRepository() {
		return func(s service.CIState) (Driver, error) { return ci(s), nil }, nil
	}

	switch e.Kind {
	case config.KindArgoWorkflows:
		client, err := argo.NewHTTPClient(e.URL, e.Namespace, e.Token, hc)
		if err != nil {
			return nil, fmt.Errorf("builtin: engine %q: %w", cfg.EngineName, err)
		}
		workflowsURL := strings.TrimSuffix(e.URL, "/") + "/workflows/" + e.Namespace + "/"
		return func(s service.CIState) (Driver, error) {
			return simpleDriverImplementation{
				cleanableRepository: repository(s),
				cleanableEngine:     argo.NewEngine(client, s, e.RefParameter, workflowsURL),
			}, nil
		}, nil
	default:
		return nil, fmt.Errorf("builtin: engine %q: unknown kind %q", cfg.EngineName, e.Kind)
	}
}
