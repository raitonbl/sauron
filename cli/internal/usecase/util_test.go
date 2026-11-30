package usecase

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/alitto/pond/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace"
	tracenoop "go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/fx"
	"go.uber.org/zap"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/app/telemetry"
	"github.com/raitonbl/sauron/cli/internal/service"
	servicemock "github.com/raitonbl/sauron/cli/internal/service/mock"
)

var errBoom = errors.New("boom")

const (
	unknownID        = "01ARZ3NDEKTSV4RRFFQ69G5FAV"
	testScenarioADir = "gitlab/merge_request/" + testScenarioA
)

// What the application gives every use case; extra adds what one of them needs on top.
func baseGraph(cfg config.Configuration, extra ...fx.Option) fx.Option {
	return fx.Options(
		fx.Supply(fx.Annotate(tracenoop.NewTracerProvider(), fx.As(new(trace.TracerProvider)))),
		fx.Supply(fx.Annotate(tracenoop.NewTracerProvider().Tracer(""), fx.As(new(trace.Tracer)))),
		fx.Supply(cfg, config.NewSecretMask(cfg), zap.NewNop(), &http.Client{}),
		fx.Provide(func() telemetry.Relay { return nil }),
		pools(),
		fx.Options(extra...),
	)
}

// The application's pool tree: an unbounded app pool, the only one with a stop hook, and its three subpools.
func pools() fx.Option {
	newStoppedAppPondPool := func(lc fx.Lifecycle) pond.Pool {
		p := newAppPondPool()
		lc.Append(fx.StopHook(p.StopAndWait))
		return p
	}
	newSubpool := func(size int) func(pond.Pool) pond.Pool {
		return func(appPondPool pond.Pool) pond.Pool { return appPondPool.NewSubpool(size) }
	}
	return fx.Provide(
		fx.Annotate(newStoppedAppPondPool, fx.ResultTags(`name:"appPondPool"`)),
		fx.Annotate(newSubpool(2), fx.ParamTags(`name:"appPondPool"`), fx.ResultTags(`name:"scenarioPondPool"`)),
		fx.Annotate(newSubpool(2), fx.ParamTags(`name:"appPondPool"`), fx.ResultTags(`name:"pluginPondPool"`)),
		fx.Annotate(newSubpool(0), fx.ParamTags(`name:"appPondPool"`), fx.ResultTags(`name:"suitePondPool"`)),
	)
}

// The app pool as the graph builds it: unbounded, with no panic recovery. A bubble
// test builds it in the bubble and never stops it.
func newAppPondPool() pond.Pool {
	return pond.NewPool(0, pond.WithoutPanicRecovery())
}

const testViewEventID = "01JDZ8VVVVVVVVVVVVVVVVVVVV"

func viewedSnapshot(reportDirectory string) service.ExecutionSnapshot {
	return service.ExecutionSnapshot{
		ID: testExecutionID, Name: "Release check", Path: "/home/dev/features", ReportDirectory: reportDirectory,
		MaximumConcurrency: 1, State: service.StateRunning, CreationDate: testNow, StartDate: testNow, EventID: testViewEventID,
	}
}

// Makes View of id call read with snapshot and the fold of events.
func expectView(executions *servicemock.MockBasedExecutionService, id string, snapshot service.ExecutionSnapshot, events ...service.Event) {
	state := &service.RunState{}
	for _, e := range events {
		state.Apply(e)
	}
	executions.On("View", id, mock.Anything).Run(func(args mock.Arguments) {
		args.Get(1).(func(service.ExecutionSnapshot, *service.RunState))(snapshot, state)
	}).Return(nil)
}

// Has expectView's parameters, so a table names either.
func expectNoExecution(executions *servicemock.MockBasedExecutionService, id string, _ service.ExecutionSnapshot, _ ...service.Event) {
	executions.On("View", id, mock.Anything).Return(service.ErrExecutionNotFound)
}

// A nil content writes no file.
func writeScenarioFile(t testing.TB, reportDirectory, directory, name string, content *string) {
	t.Helper()
	if content == nil {
		return
	}
	dir := filepath.Join(reportDirectory, filepath.FromSlash(directory))
	require.NoError(t, os.MkdirAll(dir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(*content), 0o600))
}

func cancelledContext(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	return ctx
}

func requireRefusal(t *testing.T, err error, kind ErrorKind) Error {
	t.Helper()
	var refused *Error
	require.ErrorAs(t, err, &refused)
	assert.Equal(t, kind, refused.Kind)
	return *refused
}

type viewArrangement func(executions *servicemock.MockBasedExecutionService, id string, snapshot service.ExecutionSnapshot, events ...service.Event)

func assertOnlyViewed(t *testing.T, executions *servicemock.MockBasedExecutionService, views int) {
	t.Helper()
	executions.AssertExpectations(t)
	executions.AssertNumberOfCalls(t, "View", views)
	executions.AssertNotCalled(t, "List")
	executions.AssertNotCalled(t, "Get", testExecutionID)
}

func nextEvent(t *testing.T, ch <-chan StreamEvent) StreamEvent {
	t.Helper()
	select {
	case ev, ok := <-ch:
		require.True(t, ok, "the subscription was closed")
		return ev
	case <-time.After(time.Second):
		require.FailNow(t, "no event")
		return StreamEvent{}
	}
}
