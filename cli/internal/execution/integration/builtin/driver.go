package builtin

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"go.uber.org/zap"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/builtin/argo"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/builtin/github"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/builtin/gitlab"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/expect"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/lifecycle"
)

type DriverFactory func(service.CIState) Driver

// The split stays in integration/service, for the providers; only integration sees them combined.
type Driver interface {
	service.Engine
	service.Repository
	service.ArtifactSource
	// Undoes what the scenario created on the services, the last first. Branches and runs are
	// always undone; the merge requests only when opts asks for them. An undo that fails does not
	// stop the others; their errors are joined.
	Cleanup(ctx context.Context, opts lifecycle.UndoOptions) error
}

type cleanableRepository interface {
	service.Repository
	Cleanup(ctx context.Context, opts lifecycle.UndoOptions) error
}

type cleanableEngine interface {
	service.Engine
	service.ArtifactSource
	Cleanup(ctx context.Context, opts lifecycle.UndoOptions) error
}

type externalEngineDriver struct {
	cleanableEngine
	cleanableRepository
}

// Runs first: they ran on the branches and merge requests the repository then undoes.
func (d externalEngineDriver) Cleanup(ctx context.Context, opts lifecycle.UndoOptions) error {
	return errors.Join(d.cleanableEngine.Cleanup(ctx, opts), d.cleanableRepository.Cleanup(ctx, opts))
}

func newDriverFactory(cfg config.Configuration, hc *http.Client, log *zap.Logger) (DriverFactory, error) {
	logs := expect.WithLogLimit(int64(cfg.Execution.Logs.MaxSize))
	poll := expect.WithPoll(cfg.Execution.Poll.Initial, cfg.Execution.Poll.Max)
	ciProgress := expect.WithWatch(watchProgress(log, cfg.Repository.Kind))
	var repository func(service.CIState) cleanableRepository
	var ci func(service.CIState) Driver
	switch cfg.Repository.Kind {
	case config.KindGitLab:
		client, err := newGitlabClient(cfg, hc)
		if err != nil {
			return nil, err
		}
		repository = func(s service.CIState) cleanableRepository { return gitlab.NewRepository(client, s) }
		ci = func(s service.CIState) Driver { return gitlab.NewCI(client, s, logs, poll, ciProgress) }
	case config.KindGitHub:
		client, err := newGithubClient(cfg, hc)
		if err != nil {
			return nil, err
		}
		repository = func(s service.CIState) cleanableRepository { return github.NewRepository(client, s) }
		ci = func(s service.CIState) Driver { return github.NewCI(client, hc, s, logs, poll, ciProgress) }
	case "":
		return nil, errNoRepository
	default:
		return nil, fmt.Errorf("builtin: repository: unknown kind %q", cfg.Repository.Kind)
	}

	e, ok := cfg.Engine()
	if !ok || e.IsRepositoryCI() {
		return ci, nil
	}

	switch e.Kind {
	case config.KindArgoWorkflows:
		client, err := argo.NewHTTPClient(e.URL, e.Namespace, e.Token, hc)
		if err != nil {
			return nil, fmt.Errorf("builtin: engine %q: %w", cfg.EngineName, err)
		}
		workflowsURL := argo.WorkflowsURL(e.URL, e.Namespace)
		engineProgress := expect.WithWatch(watchProgress(log, e.Kind))
		return func(s service.CIState) Driver {
			return externalEngineDriver{
				cleanableRepository: repository(s),
				cleanableEngine:     argo.NewEngine(client, s, e.GitRefParameter, workflowsURL, logs, poll, engineProgress),
			}
		}, nil
	default:
		return nil, fmt.Errorf("builtin: engine %q: unknown kind %q", cfg.EngineName, e.Kind)
	}
}
