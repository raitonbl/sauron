package usecase

import (
	"context"
	"fmt"

	"github.com/alitto/pond/v2"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/service"
)

type RunRequest struct {
	Path      string
	ReportDir string
	// Drain may be nil: the run never drains.
	Drain     <-chan struct{}
	Observers []service.Observer
}

type RunResult = service.ExecutionResult

type runUseCase struct {
	executions service.ExecutionService
	cfg        config.Configuration
	submit     func(task func()) error
}

// newRunUseCase runs each execution's drain and cancel watcher as a task of global.
func newRunUseCase(executions service.ExecutionService, cfg config.Configuration, global pond.Pool) UseCase[RunRequest, *RunResult] {
	return &runUseCase{executions: executions, cfg: cfg, submit: global.Go}
}

// Execute returns what ran together with the run's error. It returns only once the execution has ended, even
// when ctx ends first: ctx cancels the execution, it does not abandon it.
func (u *runUseCase) Execute(ctx context.Context, req RunRequest) (*RunResult, error) {
	snapshot, err := u.executions.Schedule(ctx, service.ExecutionSpec{
		Path:               req.Path,
		ReportDirectory:    req.ReportDir,
		Parameters:         u.cfg.Parameters,
		MaximumConcurrency: u.cfg.Concurrency,
		Observers:          req.Observers,
	})
	if err != nil {
		return nil, fmt.Errorf("run: %w", err)
	}
	done, watched := make(chan struct{}), make(chan struct{})
	if err := u.submit(func() {
		defer close(watched)
		u.forward(ctx, snapshot.ID, req.Drain, done)
	}); err != nil {
		// Nothing would forward the cancel: the execution is cancelled now, and Wait still reports what ran.
		_, _ = u.executions.Cancel(snapshot.ID)
		result, _ := u.executions.Wait(context.WithoutCancel(ctx), snapshot.ID)
		return result, fmt.Errorf("run: %w", err)
	}
	result, err := u.executions.Wait(context.WithoutCancel(ctx), snapshot.ID)
	close(done)
	// No Drain or Cancel may follow Execute.
	<-watched
	if err != nil {
		return result, fmt.Errorf("run: %w", err)
	}
	return result, nil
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
