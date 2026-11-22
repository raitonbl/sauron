package service

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/alitto/pond/v2"
	"github.com/cucumber/godog"
	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/zap"

	"github.com/delfimarime/sauron/cli/internal/app/config"
)

const (
	minimal = "Feature: x\n  Scenario: y\n    Given a\n"
	broken  = "Feature: x\n  Scenario: y\n    Given a\n    this line is not a step\n"
)

// newFs returns an in-memory filesystem holding files, by path.
func newFs(t *testing.T, files map[string]string) afero.Fs {
	t.Helper()
	fs := afero.NewMemMapFs()
	for path, content := range files {
		require.NoError(t, afero.WriteFile(fs, path, []byte(content), 0o600))
	}
	return fs
}

// newPool returns a pool of size that stops with the test.
func newPool(t *testing.T, size int) pond.Pool {
	t.Helper()
	p := pond.NewPool(size)
	t.Cleanup(p.StopAndWait)
	return p
}

// batchFor matches the batch of the one feature file at path, with or without logs.
func batchFor(path string, logs bool) any {
	return mock.MatchedBy(func(b batch) bool {
		return len(b.Features) == 1 && b.Features[0].Source.Path == path && (b.Logs != nil) == logs && b.Timeout == 30*time.Minute
	})
}

func TestExecutionServiceRun(t *testing.T) {
	errExec := errors.New("godog crashed")
	files := map[string]string{
		"books/smoke/b.feature":        minimal,
		"books/smoke/a.feature":        minimal,
		"books/smoke/team-a/c.feature": minimal,
		"single/deploy.feature":        minimal,
		"books/broken/a.feature":       minimal,
		"books/broken/b.feature":       broken,
	}
	passed := &report{Scenarios: []ScenarioResult{{Outcome: OutcomePassed}}}
	tests := []struct {
		name         string
		plan         ExecutionPlan
		setup        func(exec *MockBasedExecutor)
		wantFeatures []Source
		wantErr      error
	}{
		{
			name: "runs each feature file of a book as a batch of its own, with logs under the log directory",
			plan: ExecutionPlan{Path: "books/smoke", LogDir: "out"},
			setup: func(exec *MockBasedExecutor) {
				exec.On("Execute", mock.Anything, batchFor("books/smoke/a.feature", true)).Return(passed, nil).Once()
				exec.On("Execute", mock.Anything, batchFor("books/smoke/b.feature", true)).Return(passed, nil).Once()
			},
			wantFeatures: []Source{{Path: "books/smoke/a.feature", Book: "smoke"}, {Path: "books/smoke/b.feature", Book: "smoke"}},
		},
		{
			name: "a feature file given directly, without a log directory: logs are discarded",
			plan: ExecutionPlan{Path: "single/deploy.feature"},
			setup: func(exec *MockBasedExecutor) {
				exec.On("Execute", mock.Anything, batchFor("single/deploy.feature", false)).Return(passed, nil).Once()
			},
			wantFeatures: []Source{{Path: "single/deploy.feature"}},
		},
		{
			name:    "a missing path runs nothing",
			plan:    ExecutionPlan{Path: "absent"},
			wantErr: afero.ErrFileNotFound,
		},
		{
			name:    "a broken feature file runs nothing",
			plan:    ExecutionPlan{Path: "books/broken"},
			wantErr: errors.New("execution: parser: books/broken/b.feature"),
		},
		{
			name: "an executor error fails the run",
			plan: ExecutionPlan{Path: "single/deploy.feature"},
			setup: func(exec *MockBasedExecutor) {
				exec.On("Execute", mock.Anything, mock.Anything).Return(nil, errExec).Once()
			},
			wantErr: errExec,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			fs := newFs(t, files)
			exec := &MockBasedExecutor{}
			if tt.setup != nil {
				tt.setup(exec)
			}
			cfg := config.Configuration{Execution: config.Execution{ScenarioTimeout: 30 * time.Minute}}
			svc := newExecutionService(fs, NewParser(fs, noop.NewTracerProvider().Tracer("")), newDiscoveryService(fs, noop.NewTracerProvider().Tracer("")), exec, newPool(t, 4), cfg)

			// Act
			got, err := svc.Run(t.Context(), tt.plan)

			// Assert
			exec.AssertExpectations(t)
			if tt.wantErr != nil {
				require.Error(t, err)
				if !errors.Is(err, tt.wantErr) {
					assert.ErrorContains(t, err, tt.wantErr.Error())
				}
				return
			}
			require.NoError(t, err)
			require.Len(t, got.Features, len(tt.wantFeatures))
			for i, src := range tt.wantFeatures {
				assert.Equal(t, src, got.Features[i].Source)
				assert.Equal(t, passed.Scenarios, got.Features[i].Scenarios)
			}
		})
	}
}

// TestExecutionServiceRunInParallel checks the feature files of a book run at once, up
// to the pool's size: each batch waits until the other has started.
func TestExecutionServiceRunInParallel(t *testing.T) {
	// Arrange
	fs := newFs(t, map[string]string{"smoke/a.feature": minimal, "smoke/b.feature": minimal})
	var started sync.WaitGroup
	started.Add(2)
	both := make(chan struct{})
	go func() { started.Wait(); close(both) }()
	exec := &MockBasedExecutor{}
	exec.On("Execute", mock.Anything, mock.Anything).Run(func(mock.Arguments) {
		started.Done()
		select {
		case <-both:
		case <-time.After(5 * time.Second):
			t.Error("the batches did not run at the same time")
		}
	}).Return(&report{}, nil).Twice()
	svc := newExecutionService(fs, NewParser(fs, noop.NewTracerProvider().Tracer("")), newDiscoveryService(fs, noop.NewTracerProvider().Tracer("")), exec, newPool(t, 2), config.Configuration{})

	// Act
	got, err := svc.Run(t.Context(), ExecutionPlan{Path: "smoke"})

	// Assert
	require.NoError(t, err)
	require.Len(t, got.Features, 2)
	exec.AssertExpectations(t)
}

// TestExecutionServiceRunsGodogInParallel runs two godog suites at once, on the real
// executor: run with -race, it guards that godog shares no state between them.
func TestExecutionServiceRunsGodogInParallel(t *testing.T) {
	// Arrange
	feature := "Feature: x\n  Scenario: one\n    Given a\n  Scenario: two\n    Given b\n  Scenario: three\n    Given c\n"
	fs := newFs(t, map[string]string{"smoke/a.feature": feature, "smoke/b.feature": feature, "smoke/c.feature": feature})
	svc := newExecutionService(fs, NewParser(fs, noop.NewTracerProvider().Tracer("")), newDiscoveryService(fs, noop.NewTracerProvider().Tracer("")), newExecutor(zap.NewNop(), func(*godog.ScenarioContext) {}), newPool(t, 3), config.Configuration{})

	// Act
	got, err := svc.Run(t.Context(), ExecutionPlan{Path: "smoke", LogDir: "out"})

	// Assert
	require.NoError(t, err)
	require.Len(t, got.Features, 3)
	for _, f := range got.Features {
		names := make([]string, 0, len(f.Scenarios))
		for _, s := range f.Scenarios {
			assert.Equal(t, f.Source, s.Scenario.Source)
			assert.ErrorIs(t, s.Err, ErrNotImplemented)
			names = append(names, s.Scenario.Name)
		}
		assert.Equal(t, []string{"one", "two", "three"}, names, "the scenarios of %s, in the order written", f.Source.Path)
	}
}
