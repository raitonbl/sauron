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
	// Drain may be nil: the run never drains.
	Drain     <-chan struct{}
	Observers []service.Observer
}

// RunResult is how the execution ended.
type RunResult struct {
	// State is the execution's final state.
	State service.State
}

type runUseCase struct {
	executions service.ExecutionService
	cfg        config.Configuration
	submit     func(task func()) error
}

type runUseCaseParams struct {
	fx.In
	Executions  service.ExecutionService
	Cfg         config.Configuration
	AppPondPool pond.Pool `name:"appPondPool"`
}

// newRunUseCase runs each execution's drain and cancel watcher as a task of appPondPool.
func newRunUseCase(in runUseCaseParams) UseCase[RunRequest, RunResult] {
	return &runUseCase{executions: in.Executions, cfg: in.Cfg, submit: in.AppPondPool.Go}
}

// Execute returns how the execution ended together with the run's error. It returns only once the execution has ended, even
// when ctx ends first: ctx cancels the execution, it does not abandon it.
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
	if err := u.submit(func() {
		defer close(watched)
		u.forward(ctx, snapshot.ID, req.Drain, done)
	}); err != nil {
		// Nothing would forward the cancel: the execution is cancelled now, and Wait still reports how it ended.
		_, _ = u.executions.Cancel(snapshot.ID)
		final, _ := u.executions.Wait(context.WithoutCancel(ctx), snapshot.ID)
		return RunResult{State: final.State}, fmt.Errorf("run: %w", err)
	}
	final, err := u.executions.Wait(context.WithoutCancel(ctx), snapshot.ID)
	close(done)
	// No Drain or Cancel may follow Execute.
	<-watched
	if err != nil {
		return RunResult{State: final.State}, fmt.Errorf("run: %w", err)
	}
	return RunResult{State: final.State}, nil
}

// forward hands the drain and the command's cancel to execution id until done closes.
func (u *runUseCase) forward(ctx context.Context, id string, drain, done <-chan struct{}) {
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
