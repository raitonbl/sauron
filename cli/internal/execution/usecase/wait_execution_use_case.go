package usecase

import (
	"context"
	"fmt"
	"time"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
	"github.com/raitonbl/sauron/cli/pkg/event"
)

// 50 s keeps one call under the 60 s a client may allow a tool call before its first response byte.
const (
	defaultWaitTimeout = 30 * time.Second
	maximumWaitTimeout = 50 * time.Second
)

type WaitExecutionRequest struct {
	ID string
	// 0 is 30 s.
	Timeout time.Duration
	// Called with the execution after each change of a scenario's state, on the caller's goroutine; nil for none.
	Progress func(Execution)
}

type WaitExecutionResult = Execution

type waitExecutionUseCase struct {
	executions service.ExecutionService
}

func newWaitExecutionUseCase(executions service.ExecutionService) appusecase.UseCase[WaitExecutionRequest, *WaitExecutionResult] {
	return &waitExecutionUseCase{executions: executions}
}

// Returns the execution at its next state change, its end or the timeout, whichever comes first; a timeout is no error.
// It subscribes before it reads the execution, so no change falls between the two. The subscription is a dropping
// one: a slow Progress gets it dropped, and the wait then returns the current execution early.
func (uc *waitExecutionUseCase) Execute(ctx context.Context, req WaitExecutionRequest) (*WaitExecutionResult, error) {
	if req.Timeout < 0 || req.Timeout > maximumWaitTimeout {
		return nil, invalidRequest("the execution cannot be waited on",
			[]appusecase.FieldError{appusecase.InvalidField("timeout", "at most 50 seconds, 0 for 30")}, nil)
	}
	timeout := req.Timeout
	if timeout == 0 {
		timeout = defaultWaitTimeout
	}
	sub := uc.executions.Subscribe("", func(e model.APIEvent) bool {
		return e.ExecutionID == req.ID && (e.Type == eventTypeExecutionStateChange ||
			e.Type == eventTypeExecutionDelete || e.Type == eventTypeScenarioStateChange)
	})
	defer sub.Close()
	execution, err := uc.current(req.ID)
	if err != nil || execution.State.Finished() {
		return execution, err
	}
	waitCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	return uc.wait(ctx, waitCtx, sub, req)
}

// waitCtx is ctx with the timeout: its end with ctx still live is the timeout, not an error.
func (uc *waitExecutionUseCase) wait(ctx, waitCtx context.Context, sub *event.Subscription[model.APIEvent], req WaitExecutionRequest) (*WaitExecutionResult, error) {
	for {
		select {
		case <-waitCtx.Done():
			if err := ctx.Err(); err != nil {
				return nil, fmt.Errorf("wait for execution %s: %w", req.ID, err)
			}
			return uc.current(req.ID)
		case env, ok := <-sub.C():
			switch {
			case !ok || env.Reset || env.Event.Type == eventTypeExecutionStateChange:
				return uc.current(req.ID)
			case env.Event.Type == eventTypeExecutionDelete:
				return nil, appusecase.NotFound("execution", req.ID)
			case req.Progress != nil:
				execution, err := uc.current(req.ID)
				if err != nil {
					return nil, err
				}
				req.Progress(*execution)
			}
		}
	}
}

func (uc *waitExecutionUseCase) current(id string) (*WaitExecutionResult, error) {
	snapshot, err := uc.executions.Get(id)
	if err != nil {
		return nil, executionErrorOf(id, err)
	}
	execution := NewExecution(snapshot)
	return &execution, nil
}
