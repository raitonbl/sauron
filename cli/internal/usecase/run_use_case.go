package usecase

import (
	"context"
	"fmt"

	"github.com/alitto/pond/v2"
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/service"
)

type RunRequest struct {
	Path            string
	ReportDirectory string
	// Nil means the run never drains.
	Drain     <-chan struct{}
	Observers []service.Observer
}

type RunResult struct {
	FinalState service.ExecutionState
}

type runUseCase struct {
	executions          service.ExecutionService
	cfg                 config.Configuration
	submitToAppPondPool func(task func()) error
}

type runUseCaseParams struct {
	fx.In
	Executions  service.ExecutionService
	Cfg         config.Configuration
	AppPondPool pond.Pool `name:"appPondPool"`
}

func newRunUseCase(in runUseCaseParams) UseCase[RunRequest, RunResult] {
	return &runUseCase{executions: in.Executions, cfg: in.Cfg, submitToAppPondPool: in.AppPondPool.Go}
}

// Returns only once the execution has ended, even when ctx ends first: ctx cancels the execution, it does not abandon it.
func (u *runUseCase) Execute(ctx context.Context, req RunRequest) (RunResult, error) {
	snapshot, err := u.executions.Schedule(ctx, service.ExecutionSpec{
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
		return RunResult{FinalState: final.State}, fmt.Errorf("run: %w", err)
	}
	final, err := u.executions.Wait(context.WithoutCancel(ctx), snapshot.ID)
	close(done)
	// No Drain or Cancel may follow Execute.
	<-watched
	if err != nil {
		return RunResult{FinalState: final.State}, fmt.Errorf("run: %w", err)
	}
	return RunResult{FinalState: final.State}, nil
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
