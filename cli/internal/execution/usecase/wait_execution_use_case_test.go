package usecase

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
	servicemock "github.com/raitonbl/sauron/cli/internal/execution/service/mock"
	"github.com/raitonbl/sauron/cli/pkg/event"
)

type waitArrangement struct {
	executions *servicemock.MockBasedExecutionService
	bus        *event.Bus[model.APIEvent]
	cancel     context.CancelFunc
}

// Makes Get of the execution publish events, as a change landing while it reads would, then return snapshot.
func (a waitArrangement) expectGet(snapshot model.ExecutionSnapshot, publish ...model.APIEvent) {
	a.executions.On("Get", testExecutionID).Run(func(mock.Arguments) {
		for _, e := range publish {
			a.bus.Publish(e)
		}
	}).Return(snapshot, nil).Once()
}

func TestWaitExecutionUseCase(t *testing.T) {
	running := model.ExecutionSnapshot{ID: testExecutionID, State: model.ExecutionStateRunning, Count: model.ScenarioCount{Pending: 2}}
	oneDone := running
	oneDone.Count = model.ScenarioCount{Pending: 1, Passed: 1}
	bothDone := running
	bothDone.Count = model.ScenarioCount{Passed: 2}
	complete := bothDone
	complete.State = model.ExecutionStateComplete
	stateChange := model.APIEvent{ExecutionID: testExecutionID, Audience: model.AudienceAll, Type: eventTypeExecutionStateChange}
	scenarioChange := model.APIEvent{ExecutionID: testExecutionID, Audience: model.AudienceExecution, Type: eventTypeScenarioStateChange}
	deleted := model.APIEvent{ExecutionID: testExecutionID, Audience: model.AudienceAll, Type: eventTypeExecutionDelete}
	otherExecution := model.APIEvent{ExecutionID: unknownID, Audience: model.AudienceAll, Type: eventTypeExecutionStateChange}
	tests := []struct {
		name         string
		timeout      time.Duration
		setup        func(a waitArrangement)
		wantState    model.ExecutionState
		wantProgress []model.ScenarioCount
		wantErr      func(t *testing.T, err error)
	}{
		{name: "already finished", setup: func(a waitArrangement) {
			a.expectGet(complete, stateChange)
		}, wantState: model.ExecutionStateComplete},
		{name: "state change", setup: func(a waitArrangement) {
			a.expectGet(running, stateChange)
			a.expectGet(complete)
		}, wantState: model.ExecutionStateComplete},
		{name: "scenario changes then the end", setup: func(a waitArrangement) {
			a.expectGet(running, scenarioChange, scenarioChange, stateChange)
			a.expectGet(oneDone)
			a.expectGet(bothDone)
			a.expectGet(complete)
		}, wantState: model.ExecutionStateComplete, wantProgress: []model.ScenarioCount{oneDone.Count, bothDone.Count}},
		{name: "timeout, another execution's change ignored", timeout: time.Millisecond, setup: func(a waitArrangement) {
			a.expectGet(running, otherExecution)
			a.expectGet(running)
		}, wantState: model.ExecutionStateRunning},
		{name: "parent ctx cancelled", setup: func(a waitArrangement) {
			a.executions.On("Get", testExecutionID).Run(func(mock.Arguments) { a.cancel() }).Return(running, nil).Once()
		}, wantErr: isError(context.Canceled)},
		{name: "subscription dropped", setup: func(a waitArrangement) {
			a.executions.On("Get", testExecutionID).Run(func(mock.Arguments) { a.bus.Close() }).Return(running, nil).Once()
			a.expectGet(running)
		}, wantState: model.ExecutionStateRunning},
		{name: "deleted", setup: func(a waitArrangement) {
			a.expectGet(running, deleted)
		}, wantErr: refusedAs(appusecase.ErrorKindNotFound)},
		{name: "unknown id", setup: func(a waitArrangement) {
			a.executions.On("Get", testExecutionID).Return(model.ExecutionSnapshot{}, service.ErrExecutionNotFound).Once()
		}, wantErr: refusedAs(appusecase.ErrorKindNotFound)},
		{name: "timeout above 50 s", timeout: 51 * time.Second, setup: func(waitArrangement) {}, wantErr: refusedAs(appusecase.ErrorKindInvalid)},
		{name: "negative timeout", timeout: -time.Second, setup: func(waitArrangement) {}, wantErr: refusedAs(appusecase.ErrorKindInvalid)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			a := waitArrangement{executions: &servicemock.MockBasedExecutionService{}, bus: event.New[model.APIEvent](), cancel: cancel}
			var sub *event.Subscription[model.APIEvent]
			subscribe := a.executions.On("Subscribe", "", mock.Anything).Maybe()
			subscribe.Run(func(args mock.Arguments) {
				accept, _ := args.Get(1).(func(model.APIEvent) bool)
				sub = a.bus.Subscribe("", event.WithFilter(accept))
				subscribe.Return(sub)
			})
			tt.setup(a)
			var progress []model.ScenarioCount
			uc := newWaitExecutionUseCase(a.executions)

			// Act
			got, err := uc.Execute(ctx, WaitExecutionRequest{ID: testExecutionID, Timeout: tt.timeout, Progress: func(e Execution) {
				progress = append(progress, e.ScenarioCount)
			}})

			// Assert
			a.executions.AssertExpectations(t)
			requireClosed(t, sub)
			assert.Equal(t, tt.wantProgress, progress)
			if tt.wantErr != nil {
				assert.Nil(t, got)
				tt.wantErr(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.wantState, got.State)
		})
	}
}

// Nil when nothing subscribed; what the channel still holds is drained first.
func requireClosed(t *testing.T, sub *event.Subscription[model.APIEvent]) {
	t.Helper()
	if sub == nil {
		return
	}
	for {
		select {
		case _, ok := <-sub.C():
			if !ok {
				return
			}
		default:
			require.Fail(t, "the subscription is still open")
			return
		}
	}
}
