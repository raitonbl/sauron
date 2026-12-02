package usecase

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/alitto/pond/v2"
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
)

type RunRequest struct {
	// shortcut: Path is read as it is until Source replaces it.
	Path string
	// What the run reads, already open: cmd closes it.
	Source *service.ProjectSource
	// As service.ParseSelection takes them.
	Scenario []string
	// The execution's name; "" names it after the path's last element.
	Name            string
	ReportDirectory string
	// Nil means the run never drains.
	Drain     <-chan struct{}
	Observers []service.Observer
}

// ExecutionID is set once the execution is scheduled.
type RunResult struct {
	ExecutionID string
	FinalState  model.ExecutionState
}

const runRefused = "the run cannot start"

type runUseCase struct {
	executions          service.ExecutionService
	parameters          appusecase.UseCase[ListProjectParametersRequest, *ListProjectParametersResult]
	cfg                 config.Configuration
	submitToAppPondPool func(task func()) error
}

type runUseCaseParams struct {
	fx.In
	Executions  service.ExecutionService
	Parameters  appusecase.UseCase[ListProjectParametersRequest, *ListProjectParametersResult]
	Cfg         config.Configuration
	AppPondPool pond.Pool `name:"appPondPool"`
}

func newRunUseCase(in runUseCaseParams) appusecase.UseCase[RunRequest, RunResult] {
	return &runUseCase{executions: in.Executions, parameters: in.Parameters, cfg: in.Cfg, submitToAppPondPool: in.AppPondPool.Go}
}

// Returns only once the execution has ended, even when ctx ends first: ctx cancels the execution, it does not abandon it.
// A collection's parameters are checked first, the configuration holding their defaults (CollectionParameterDefaults):
// a refused one starts no execution.
func (u *runUseCase) Execute(ctx context.Context, req RunRequest) (RunResult, error) {
	if err := u.checkParameters(ctx, req.Path); err != nil {
		return RunResult{}, err
	}
	snapshot, err := u.executions.Schedule(ctx, service.ExecutionSpec{
		Name:               u.executionName(req),
		Path:               req.Path,
		ReportDirectory:    req.ReportDirectory,
		Parameters:         u.cfg.Parameters,
		MaximumConcurrency: u.cfg.Concurrency,
		Observers:          req.Observers,
	})
	if err != nil {
		return RunResult{}, fmt.Errorf("run: %w", err)
	}
	done, watched := make(chan struct{}), make(chan struct{})
	if err := u.submitToAppPondPool(func() {
		defer close(watched)
		u.forwardDrainAndCancel(ctx, snapshot.ID, req.Drain, done)
	}); err != nil {
		// Nothing would forward the cancel: the execution is cancelled now, and Wait still reports how it ended.
		_, _ = u.executions.Cancel(snapshot.ID)
		final, _ := u.executions.Wait(context.WithoutCancel(ctx), snapshot.ID)
		return RunResult{ExecutionID: snapshot.ID, FinalState: final.State}, fmt.Errorf("run: %w", err)
	}
	final, err := u.executions.Wait(context.WithoutCancel(ctx), snapshot.ID)
	close(done)
	// No Drain or Cancel may follow Execute.
	<-watched
	if err != nil {
		return RunResult{ExecutionID: snapshot.ID, FinalState: final.State}, fmt.Errorf("run: %w", err)
	}
	return RunResult{ExecutionID: snapshot.ID, FinalState: final.State}, nil
}

// A feature file's run checks none.
func (u *runUseCase) checkParameters(ctx context.Context, path string) error {
	if info, err := os.Stat(path); err != nil || !info.IsDir() {
		return nil
	}
	used, err := u.parameters.Execute(ctx, ListProjectParametersRequest{Path: path, unmasked: true})
	if err != nil {
		return err
	}
	if _, refused := parameterValues(used.Items, u.cfg.Parameters); len(refused) > 0 {
		return invalidRequest(runRefused, refused, nil)
	}
	return nil
}

// The request's name, else the last element of its absolute path, so "." names the current folder.
func (u *runUseCase) executionName(req RunRequest) string {
	if req.Name != "" {
		return req.Name
	}
	path, err := filepath.Abs(req.Path)
	if err != nil {
		path = filepath.Clean(req.Path)
	}
	return filepath.Base(path)
}

func (u *runUseCase) forwardDrainAndCancel(ctx context.Context, id string, drain, done <-chan struct{}) {
	for {
		// Drain and Cancel fail only for a finished or forgotten execution, and Wait reports the run.
		select {
		case <-drain:
			_ = u.executions.Drain(id)
			drain = nil
		case <-ctx.Done():
			_, _ = u.executions.Cancel(id)
			return
		case <-done:
			return
		}
	}
}
