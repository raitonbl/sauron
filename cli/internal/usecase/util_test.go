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
	"github.com/raitonbl/sauron/cli/internal/service/discovery"
	servicemock "github.com/raitonbl/sauron/cli/internal/service/mock"
	servicerunner "github.com/raitonbl/sauron/cli/internal/service/runner"
	"github.com/raitonbl/sauron/cli/internal/service/scheduler"
)

var errBoom = errors.New("boom")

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

// pools provides the graph's pool tree, as the application builds it: an unbounded global, the only one with a
// stop hook, and its scenarios, plugins and suites subpools, the first two of two workers.
func pools() fx.Option {
	newStoppedGlobal := func(lc fx.Lifecycle) pond.Pool {
		p := newGlobal()
		lc.Append(fx.StopHook(p.StopAndWait))
		return p
	}
	newSubpool := func(size int) func(pond.Pool) pond.Pool {
		return func(global pond.Pool) pond.Pool { return global.NewSubpool(size) }
	}
	return fx.Provide(
		fx.Annotate(newStoppedGlobal, fx.ResultTags(`name:"global"`)),
		fx.Annotate(newSubpool(2), fx.ParamTags(`name:"global"`), fx.ResultTags(`name:"scenarios"`)),
		fx.Annotate(newSubpool(2), fx.ParamTags(`name:"global"`), fx.ResultTags(`name:"plugins"`)),
		fx.Annotate(newSubpool(0), fx.ParamTags(`name:"global"`), fx.ResultTags(`name:"suites"`)),
	)
}

// newGlobal is the global pool as the graph builds it: unbounded, with no panic recovery. A bubble
// test builds it in the bubble and never stops it.
func newGlobal() pond.Pool {
	return pond.NewPool(0, pond.WithoutPanicRecovery())
}

// writeFiles writes files, by slash-separated path, under a new temporary directory and
// returns it.
func writeFiles(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	}
	return dir
}

// runServices and validateServices are the service layer the commands wire beside each use case.
func runServices() fx.Option {
	return fx.Options(discovery.NewFxOptions(), servicerunner.NewFxOptions())
}

// runGraph is what run's command wires beside its use case: the services, and the scheduler over the graph's own runner.
func runGraph() fx.Option {
	return fx.Options(runServices(), scheduler.NewFxOptions(), fx.Provide(func(r service.Runner) service.RunnerFactory {
		return func(ctx context.Context, _ config.Configuration, p service.ExecutionPlan) (*service.ExecutionResult, error) {
			return r.Run(ctx, p)
		}
	}))
}

func validateServices() fx.Option {
	return discovery.NewFxOptions()
}

// serverServices is what the server's command wires beside the use cases: discovery and the scheduler over factory.
func serverServices(factory service.RunnerFactory) fx.Option {
	return fx.Options(validateServices(), scheduler.NewFxOptions(), fx.Supply(factory))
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
func writeScenarioFile(t *testing.T, reportDirectory, directory, name string, content *string) {
	t.Helper()
	if content == nil {
		return
	}
	dir := filepath.Join(reportDirectory, filepath.FromSlash(directory))
	require.NoError(t, os.MkdirAll(dir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(*content), 0o600))
}
