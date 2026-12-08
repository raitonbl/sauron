package usecase

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"

	"github.com/alitto/pond/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"
	"go.uber.org/fx/fxtest"
	"go.uber.org/zap/zapcore"

	"github.com/raitonbl/sauron/cli/internal/app"
	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
	"github.com/raitonbl/sauron/cli/internal/execution/service/discovery"
	servicemock "github.com/raitonbl/sauron/cli/internal/execution/service/mock"
)

var errBoom = errors.New("boom")

// What a preset's value is filled from: the nexus server, whose token no fill reaches.
var presetConfig = config.Configuration{HTTP: config.HTTP{Servers: map[string]config.Server{
	"nexus": {URL: "https://nexus.local", Security: config.Security{Type: config.SecurityBearer, Token: "s3cr3t"}},
}}}

const presetRunTimeReason = `parameter "branch": runtime: dynamic value "{{ .Git.Branch }}": .Git.Branch is known only to a run: a preset names only .Configuration, .HTTP.Servers and .Date`

const (
	unknownID        = "01ARZ3NDEKTSV4RRFFQ69G5FAV"
	testScenarioADir = "gitlab/merge_request/" + testScenarioA
)

// The application's base graph, with its stderr discarded; extra adds what one use case needs on top.
func baseGraph(cfg config.Configuration, extra ...fx.Option) fx.Option {
	return fx.Options(
		app.NewFxOption(testBuild, cfg),
		fx.Decorate(fx.Annotate(func() zapcore.WriteSyncer { return zapcore.AddSync(io.Discard) }, fx.ResultTags(`name:"stderr"`))),
		fx.Options(extra...),
	)
}

// The app pool as the graph builds it: unbounded, with no panic recovery. A bubble
// test builds it in the bubble and never stops it.
func newAppPondPool() pond.Pool {
	return pond.NewPool(0, pond.WithoutPanicRecovery())
}

const testViewEventID = "01JDZ8VVVVVVVVVVVVVVVVVVVV"

func viewedSnapshot(reportDirectory string) model.ExecutionSnapshot {
	return model.ExecutionSnapshot{
		ID: testExecutionID, Name: "Release check", Path: "/home/dev/features", ReportDirectory: reportDirectory,
		MaximumConcurrency: 1, State: model.ExecutionStateRunning, CreationDate: testNow, StartDate: testNow, EventID: testViewEventID,
	}
}

// Makes View of id call read with snapshot and the fold of events.
func expectView(executions *servicemock.MockBasedExecutionService, id string, snapshot model.ExecutionSnapshot, events ...model.Event) {
	state := &model.RunState{}
	for _, e := range events {
		state.Apply(e)
	}
	executions.On("View", id, mock.Anything).Run(func(args mock.Arguments) {
		args.Get(1).(func(model.ExecutionSnapshot, *model.RunState))(snapshot, state)
	}).Return(nil)
}

// Has expectView's parameters, so a table names either.
func expectNoExecution(executions *servicemock.MockBasedExecutionService, id string, _ model.ExecutionSnapshot, _ ...model.Event) {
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

func requireRefusal(t *testing.T, err error, kind appusecase.ErrorKind) appusecase.Error {
	t.Helper()
	var refused *appusecase.Error
	require.ErrorAs(t, err, &refused)
	assert.Equal(t, kind, refused.Kind)
	return *refused
}

type viewArrangement func(executions *servicemock.MockBasedExecutionService, id string, snapshot model.ExecutionSnapshot, events ...model.Event)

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

// The discovery and the parser the server's graph builds, for a test that reads real feature files.
func featureServices(t *testing.T) (service.DiscoveryService, service.FeatureParser) {
	t.Helper()
	var graph struct {
		fx.In
		Discovery service.DiscoveryService
		Parser    service.FeatureParser
	}
	app := fxtest.New(t, baseGraph(config.Configuration{}), discovery.NewFxOption(), fx.Populate(&graph))
	app.RequireStart()
	t.Cleanup(app.RequireStop)
	return graph.Discovery, graph.Parser
}

// Writes each file, relative to dir, making its folders.
func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
		require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	}
}

// The sample at testdata/golden/<name> of the REST adapter equals got; with -update, got is written there first.
func assertMatchesRESTSample(t *testing.T, name string, got []byte) {
	t.Helper()
	path := filepath.Join("..", "..", "console", "server", "rest", "testdata", "golden", name)
	if *update {
		require.NoError(t, os.WriteFile(path, got, 0o644))
	}
	want, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, string(want), string(got))
}
