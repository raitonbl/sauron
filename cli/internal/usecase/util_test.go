package usecase

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/alitto/pond/v2"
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

// runFunc is a service.Runner made of one function.
type runFunc func(ctx context.Context, plan service.RunPlan) error

func (f runFunc) Run(ctx context.Context, plan service.RunPlan) error {
	return f(ctx, plan)
}

// baseGraph is what the application gives every use case: cfg and its mask, a silent logger, a no-op
// tracer provider and its tracer, no relay, an HTTP client and the pool tree. extra adds what one use case needs on top.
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

// pools provides the graph's pool tree, as the application builds it: an unbounded app pool, the only one with a
// stop hook, and its scenarios, plugins and suites subpools, the first two of two workers.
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

// newAppPondPool is the app pool as the graph builds it: unbounded, with no panic recovery. A bubble
// test builds it in the bubble and never stops it.
func newAppPondPool() pond.Pool {
	return pond.NewPool(0, pond.WithoutPanicRecovery())
}

// testViewEventID is the event id of every snapshot a mocked View hands to read.
const testViewEventID = "01JDZ8VVVVVVVVVVVVVVVVVVVV"

func viewedSnapshot(reportDirectory string) service.ExecutionSnapshot {
	return service.ExecutionSnapshot{
		ID: testExecutionID, Name: "Release check", Path: "/home/dev/features", ReportDirectory: reportDirectory,
		MaximumConcurrency: 1, State: service.StateRunning, CreationDate: testNow, StartDate: testNow, EventID: testViewEventID,
	}
}

// expectView makes View of id call read with snapshot and the fold of events.
func expectView(executions *servicemock.MockBasedExecutionService, id string, snapshot service.ExecutionSnapshot, events ...service.Event) {
	state := &service.RunState{}
	for _, e := range events {
		state.Apply(e)
	}
	executions.On("View", id, mock.Anything).Run(func(args mock.Arguments) {
		args.Get(1).(func(service.ExecutionSnapshot, *service.RunState))(snapshot, state)
	}).Return(nil)
}

// expectNoExecution has expectView's parameters, so a table names either.
func expectNoExecution(executions *servicemock.MockBasedExecutionService, id string, _ service.ExecutionSnapshot, _ ...service.Event) {
	executions.On("View", id, mock.Anything).Return(service.ErrNotFound)
}

// writeScenarioFile writes content, when given, as name in the scenario's report folder.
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
