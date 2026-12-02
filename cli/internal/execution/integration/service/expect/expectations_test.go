package expect

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/plugin-sdk/pkg/watch"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/workspace"
)

func TestExpectationsWorkflowStatusShouldBe(t *testing.T) {
	tests := []struct {
		name    string
		run     Run
		want    service.Status
		wantErr error
		wantMsg string
	}{
		{name: "the status is reached", run: Run{Status: service.StatusSucceeded}, want: service.StatusSucceeded},
		{name: "another final status", run: Run{Status: service.StatusFailed}, want: service.StatusSucceeded, wantErr: service.ErrUnexpectedStatus, wantMsg: "acme: workflow: unexpected status: ended FAILED, expected SUCCEEDED"},
		{name: "a status with no equivalent", run: Run{StatusErr: errNoEquivalent}, want: service.StatusSucceeded, wantErr: errNoEquivalent, wantMsg: "acme: status has no equivalent"},
		{name: "a status error that carries the prefix", run: Run{StatusErr: errOwned}, want: service.StatusSucceeded, wantErr: errOwned, wantMsg: "acme: status has no equivalent"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, ctx context.Context) {
				// Arrange
				src := newSource(t)
				src.On("Run", mock.Anything, testRun).Return(tt.run, nil)
				x := newExpectations(t, src)

				// Act
				err := x.WorkflowStatusShouldBe(ctx, tt.want)

				// Assert
				require.ErrorIs(t, err, tt.wantErr)
				if tt.wantErr != nil {
					assert.EqualError(t, err, tt.wantMsg)
				}
			})
		})
	}
}

func TestExpectationsWorkflowShouldTake(t *testing.T) {
	tests := []struct {
		name     string
		sentence func(Expectations[int64], context.Context, time.Duration) error
		run      Run
		wantErr  error
		wantMsg  string
	}{
		{name: "at most, within the bound", sentence: Expectations[int64].WorkflowShouldTakeAtMost, run: Run{Status: service.StatusSucceeded, Duration: 4 * time.Minute}},
		{name: "at most, over the bound", sentence: Expectations[int64].WorkflowShouldTakeAtMost, run: Run{Status: service.StatusSucceeded, Duration: 6 * time.Minute}, wantErr: ErrNotMet, wantMsg: "acme: expectation not met: workflow took 6m0s, at most 5m0s expected"},
		{name: "at most, never finishes", sentence: Expectations[int64].WorkflowShouldTakeAtMost, run: Run{Status: service.StatusRunning}, wantErr: watch.ErrExpired, wantMsg: "acme: watch: expired: context deadline exceeded: the workflow is RUNNING"},
		{name: "at least, over the bound", sentence: Expectations[int64].WorkflowShouldTakeAtLeast, run: Run{Status: service.StatusSucceeded, Duration: 6 * time.Minute}},
		{name: "at least, under the bound", sentence: Expectations[int64].WorkflowShouldTakeAtLeast, run: Run{Status: service.StatusSucceeded, Duration: 4 * time.Minute}, wantErr: ErrNotMet, wantMsg: "acme: expectation not met: workflow took 4m0s, at least 5m0s expected"},
		{name: "at least, never finishes", sentence: Expectations[int64].WorkflowShouldTakeAtLeast, run: Run{Status: service.StatusRunning}, wantErr: watch.ErrExpired, wantMsg: "acme: watch: expired: context deadline exceeded: the workflow is RUNNING"},
		{name: "at most, a workflow waiting for a user", sentence: Expectations[int64].WorkflowShouldTakeAtMost, run: Run{Status: service.StatusWaiting}, wantErr: service.ErrUnexpectedStatus, wantMsg: "acme: workflow: unexpected status: WAITING, waiting for a user"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, ctx context.Context) {
				// Arrange
				src := newSource(t)
				src.On("Run", mock.Anything, testRun).Return(tt.run, nil)
				x := newExpectations(t, src)

				// Act
				err := tt.sentence(x, ctx, 5*time.Minute)

				// Assert
				require.ErrorIs(t, err, tt.wantErr)
				if tt.wantErr != nil {
					assert.EqualError(t, err, tt.wantMsg)
				}
			})
		})
	}
}

func TestExpectationsJobShouldTake(t *testing.T) {
	built := func(d time.Duration) Job { return Job{Name: "build", Status: service.StatusSucceeded, Duration: d} }
	tests := []struct {
		name     string
		sentence func(Expectations[int64], context.Context, string, time.Duration) error
		jobs     []Job
		wantErr  error
		wantMsg  string
	}{
		{name: "at most, within the bound", sentence: Expectations[int64].JobShouldTakeAtMost, jobs: []Job{built(4 * time.Minute)}},
		{name: "at most, over the bound", sentence: Expectations[int64].JobShouldTakeAtMost, jobs: []Job{built(6 * time.Minute)}, wantErr: ErrNotMet, wantMsg: "acme: expectation not met: job build took 6m0s, at most 5m0s expected"},
		{name: "at most, a matrix member over the bound", sentence: Expectations[int64].JobShouldTakeAtMost, jobs: []Job{
			{Name: "build: [a]", Status: service.StatusSucceeded, Duration: time.Minute},
			{Name: "build: [b]", Status: service.StatusFailed, Duration: 6 * time.Minute},
		}, wantErr: ErrNotMet, wantMsg: "acme: expectation not met: job build: [b] took 6m0s, at most 5m0s expected"},
		{name: "at most, never finishes", sentence: Expectations[int64].JobShouldTakeAtMost, jobs: []Job{{Name: "build", Status: service.StatusRunning}}, wantErr: watch.ErrExpired, wantMsg: `acme: watch: expired: context deadline exceeded: job "build" is RUNNING`},
		{name: "at least, over the bound", sentence: Expectations[int64].JobShouldTakeAtLeast, jobs: []Job{built(6 * time.Minute)}},
		{name: "at least, under the bound", sentence: Expectations[int64].JobShouldTakeAtLeast, jobs: []Job{built(4 * time.Minute)}, wantErr: ErrNotMet, wantMsg: "acme: expectation not met: job build took 4m0s, at least 5m0s expected"},
		{name: "at least, never finishes", sentence: Expectations[int64].JobShouldTakeAtLeast, jobs: []Job{{Name: "build", Status: service.StatusRunning}}, wantErr: watch.ErrExpired, wantMsg: `acme: watch: expired: context deadline exceeded: job "build" is RUNNING`},
		{name: "at least, a status with no equivalent", sentence: Expectations[int64].JobShouldTakeAtLeast, jobs: []Job{{Name: "build", StatusErr: errNoEquivalent}}, wantErr: errNoEquivalent, wantMsg: "acme: status has no equivalent (job build)"},
		{name: "a status error that carries the prefix", sentence: Expectations[int64].JobShouldTakeAtLeast, jobs: []Job{{Name: "build", StatusErr: errOwned}}, wantErr: errOwned, wantMsg: "acme: status has no equivalent (job build)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, ctx context.Context) {
				// Arrange
				src := newSource(t)
				src.On("Jobs", mock.Anything, testRun, false).Return(tt.jobs, nil)
				x := newExpectations(t, src)

				// Act
				err := tt.sentence(x, ctx, "build", 5*time.Minute)

				// Assert
				require.ErrorIs(t, err, tt.wantErr)
				if tt.wantErr != nil {
					assert.EqualError(t, err, tt.wantMsg)
				}
			})
		})
	}
}

func TestExpectationsAwaitFinishedJobs(t *testing.T) {
	errUse := errors.New("acme: cannot use the jobs")
	tests := []struct {
		name     string
		jobs     []Job
		useErr   error
		wantUsed []string
		wantErr  error
		wantMsg  string
	}{
		{name: "every job finished", jobs: []Job{{Name: "build: [a]", Status: service.StatusSucceeded}, {Name: "build: [b]", Status: service.StatusFailed}, {Name: "lint", Status: service.StatusRunning}}, wantUsed: []string{"build: [a]", "build: [b]"}},
		{name: "one still runs", jobs: []Job{{Name: "build: [a]", Status: service.StatusSucceeded}, {Name: "build: [b]", Status: service.StatusRunning}}, wantErr: watch.ErrExpired, wantMsg: `acme: watch: expired: context deadline exceeded: job "build: [b]" is RUNNING`},
		{name: "no job matches", jobs: []Job{{Name: "lint", Status: service.StatusSucceeded}}, wantErr: watch.ErrExpired, wantMsg: `acme: watch: expired: context deadline exceeded: no job "build" yet`},
		{name: "a job waits for a user", jobs: []Job{{Name: "build", Status: service.StatusWaiting}}, wantErr: service.ErrUnexpectedStatus, wantMsg: "acme: job build: unexpected status: WAITING, waiting for a user"},
		{name: "a status with no equivalent", jobs: []Job{{Name: "build", StatusErr: errNoEquivalent}}, wantErr: errNoEquivalent, wantMsg: "acme: status has no equivalent (job build)"},
		{name: "a status error that carries the prefix", jobs: []Job{{Name: "build", StatusErr: errOwned}}, wantErr: errOwned, wantMsg: "acme: status has no equivalent (job build)"},
		{name: "the use fails", jobs: []Job{{Name: "build", Status: service.StatusSucceeded}}, useErr: errUse, wantUsed: []string{"build"}, wantErr: errUse, wantMsg: "acme: cannot use the jobs"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, ctx context.Context) {
				// Arrange
				src := newSource(t)
				src.On("Jobs", mock.Anything, testRun, false).Return(tt.jobs, nil)
				x := newExpectations(t, src)
				var used []string
				use := func(run int64, jobs []Job) error {
					assert.Equal(t, testRun, run)
					for _, j := range jobs {
						used = append(used, j.Name)
					}
					return tt.useErr
				}

				// Act
				err := x.AwaitFinishedJobs(ctx, "build", use)

				// Assert
				require.ErrorIs(t, err, tt.wantErr)
				assert.Equal(t, tt.wantUsed, used)
				if tt.wantErr != nil {
					assert.EqualError(t, err, tt.wantMsg)
				}
			})
		})
	}
}

func TestExpectationsRequireFailsAtOnce(t *testing.T) {
	// Arrange
	src := newSource(t)
	x := New[int64]("acme", newLocatorWithoutProject(t), src, newFolder(t.TempDir()))

	// Act
	err := x.JobStatusShouldBe(t.Context(), "build", "SUCCEEDED")

	// Assert
	require.ErrorIs(t, err, errNoProject)
	src.AssertNotCalled(t, "Jobs", mock.Anything, mock.Anything, mock.Anything)
}

var errNoStages = errors.New("acme: jobs have no stage")

func TestExpectationsJobsShouldBeRefusesAStageBeforeReading(t *testing.T) {
	// Arrange
	src := newSource(t)
	x := newExpectations(t, src, WithoutStages(errNoStages))

	// Act
	err := x.JobsShouldBeExactly(t.Context(), []service.JobRow{{Name: "lint", Stage: "check"}})

	// Assert
	require.ErrorIs(t, err, errNoStages)
	src.AssertNotCalled(t, "Jobs", mock.Anything, mock.Anything, mock.Anything)
}

func TestExpectationsJobsShouldBe(t *testing.T) {
	tests := []struct {
		name          string
		opts          []Option
		rows          []service.JobRow
		jobs          []Job
		wantWithStart bool
	}{
		{name: "the table holds", rows: []service.JobRow{{Name: "lint", Status: service.StatusSucceeded}}, jobs: []Job{{Name: "lint", Status: service.StatusSucceeded}}},
		{name: "a start column reads the start", rows: []service.JobRow{{Name: "lint", Start: service.StartAuto}}, jobs: []Job{{Name: "lint", Start: service.StartAuto}}, wantWithStart: true},
		{name: "no stage on a provider without stages", opts: []Option{WithoutStages(errNoStages)}, rows: []service.JobRow{{Name: "lint"}}, jobs: []Job{{Name: "lint"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, ctx context.Context) {
				// Arrange
				src := newSource(t)
				src.On("Jobs", mock.Anything, testRun, tt.wantWithStart).Return(tt.jobs, nil)
				x := newExpectations(t, src, tt.opts...)

				// Act
				err := x.JobsShouldBeExactly(ctx, tt.rows)

				// Assert
				require.NoError(t, err)
			})
		})
	}
}

func TestExpectationsJobShouldExist(t *testing.T) {
	tests := []struct {
		name     string
		sentence func(Expectations[int64], context.Context, string) error
		polls    [][]Job
		wantErr  error
		wantMsg  string
	}{
		{name: "the job appears", sentence: Expectations[int64].JobShouldExist, polls: [][]Job{nil, {{Name: "build"}}}},
		{name: "the job never appears", sentence: Expectations[int64].JobShouldExist, polls: [][]Job{{{Name: "lint"}}}, wantErr: watch.ErrExpired, wantMsg: `acme: watch: expired: context deadline exceeded: no job "build" yet`},
		{name: "no job, and there is none", sentence: Expectations[int64].NoJobShouldExist, polls: [][]Job{{{Name: "lint"}}}},
		{name: "no job, but it exists", sentence: Expectations[int64].NoJobShouldExist, polls: [][]Job{{{Name: "build: [a]"}}}, wantErr: ErrNotMet, wantMsg: `acme: expectation not met: job "build: [a]" exists`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, ctx context.Context) {
				// Arrange
				src := newSource(t)
				src.On("Jobs", mock.Anything, testRun, false).Return(sequence(tt.polls...), nil)
				x := newExpectations(t, src)

				// Act
				err := tt.sentence(x, ctx, "build")

				// Assert
				require.ErrorIs(t, err, tt.wantErr)
				if tt.wantErr != nil {
					assert.EqualError(t, err, tt.wantMsg)
				}
			})
		})
	}
}

func TestExpectationsJobLogShould(t *testing.T) {
	done := Job{Name: "build", Status: service.StatusSucceeded}
	running := Job{Name: "build", Status: service.StatusRunning}
	logs := func(log string) func(*MockBasedRunSource) {
		return func(src *MockBasedRunSource) {
			src.On("Log", mock.Anything, testRun, done, mock.Anything).Return(log, nil).Once()
		}
	}
	tests := []struct {
		name     string
		sentence func(Expectations[int64], context.Context, string, string) error
		job      Job
		setup    func(*MockBasedRunSource)
		wantErr  error
		wantMsg  string
	}{
		{name: "contain: finished with it", sentence: Expectations[int64].JobLogShouldContain, job: done, setup: logs("built ok")},
		{name: "contain: finished without it", sentence: Expectations[int64].JobLogShouldContain, job: done, setup: logs("failed"), wantErr: ErrNotMet, wantMsg: `acme: expectation not met: job build finished and its log does not contain "built ok"`},
		{name: "contain: never finishes", sentence: Expectations[int64].JobLogShouldContain, job: running, setup: func(*MockBasedRunSource) {}, wantErr: watch.ErrExpired, wantMsg: `acme: watch: expired: context deadline exceeded: job "build" is RUNNING`},
		{name: "not contain: finished without it", sentence: Expectations[int64].JobLogShouldNotContain, job: done, setup: logs("failed")},
		{name: "not contain: finished with it", sentence: Expectations[int64].JobLogShouldNotContain, job: done, setup: logs("built ok"), wantErr: ErrNotMet, wantMsg: `acme: expectation not met: job build log should not contain "built ok"`},
		{name: "not contain: never finishes", sentence: Expectations[int64].JobLogShouldNotContain, job: running, setup: func(*MockBasedRunSource) {}, wantErr: watch.ErrExpired, wantMsg: `acme: watch: expired: context deadline exceeded: job "build" is RUNNING`},
		{name: "match: finished with a match", sentence: asTextSentence(Expectations[int64].JobLogShouldMatch), job: done, setup: logs("built ok")},
		{name: "match: finished without it", sentence: asTextSentence(Expectations[int64].JobLogShouldMatch), job: done, setup: logs("failed"), wantErr: ErrNotMet, wantMsg: `acme: expectation not met: job build finished and its log does not match "built ok"`},
		{name: "not match: finished without it", sentence: asTextSentence(Expectations[int64].JobLogShouldNotMatch), job: done, setup: logs("failed")},
		{name: "not match: finished with a match", sentence: asTextSentence(Expectations[int64].JobLogShouldNotMatch), job: done, setup: logs("built ok"), wantErr: ErrNotMet, wantMsg: `acme: expectation not met: job build log should not match "built ok"`},
		{name: "contain: a job waiting for a user", sentence: Expectations[int64].JobLogShouldContain, job: Job{Name: "build", Status: service.StatusWaiting}, setup: func(*MockBasedRunSource) {}, wantErr: service.ErrUnexpectedStatus, wantMsg: "acme: job build: unexpected status: WAITING, waiting for a user"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, ctx context.Context) {
				// Arrange
				src := newSource(t)
				src.On("Jobs", mock.Anything, testRun, false).Return([]Job{tt.job}, nil)
				tt.setup(src)
				x := newExpectations(t, src)

				// Act
				err := tt.sentence(x, ctx, "build", "built ok")

				// Assert
				require.ErrorIs(t, err, tt.wantErr)
				if tt.wantErr != nil {
					assert.EqualError(t, err, tt.wantMsg)
				}
			})
		})
	}
}

func TestExpectationsJobLogIsReadOnceFinished(t *testing.T) {
	inBubble(t, func(t *testing.T, ctx context.Context) {
		// Arrange
		running := []Job{{Name: "build: [a]", Status: service.StatusSucceeded}, {Name: "build: [b]", Status: service.StatusRunning}}
		done := []Job{running[0], {Name: "build: [b]", Status: service.StatusFailed}}
		src := newSource(t)
		src.On("Jobs", mock.Anything, testRun, false).Return(sequence(running, running, running, done), nil)
		src.On("Log", mock.Anything, testRun, done[0], mock.Anything).Return("built ok", nil).Once()
		src.On("Log", mock.Anything, testRun, done[1], mock.Anything).Return("built ok", nil).Once()
		x := newExpectations(t, src)

		// Act
		err := x.JobLogShouldContain(ctx, "build", "built ok")

		// Assert
		require.NoError(t, err)
		src.AssertNumberOfCalls(t, "Jobs", 4)
	})
}

func TestExpectationsReadLog(t *testing.T) {
	const limit = 8
	done := Job{Name: "build", Status: service.StatusSucceeded}
	tests := []struct {
		name    string
		dir     func(t *testing.T) string
		setup   func(*MockBasedRunSource)
		want    bool
		wantErr error
		wantMsg string
	}{
		{
			name: "a log at the limit",
			dir:  func(t *testing.T) string { return t.TempDir() },
			setup: func(src *MockBasedRunSource) {
				src.On("Log", mock.Anything, testRun, done, mock.Anything).Return("built ok", nil)
			},
			want: true,
		},
		{
			name: "a log one byte over the limit",
			dir:  func(t *testing.T) string { return t.TempDir() },
			setup: func(src *MockBasedRunSource) {
				src.On("Log", mock.Anything, testRun, done, mock.Anything).Return("built ok!", nil)
			},
			wantErr: errLogTooLarge,
			wantMsg: "job build log: more than execution.logs.max_size (8 bytes)",
		},
		{
			name: "the source fails",
			dir:  func(t *testing.T) string { return t.TempDir() },
			setup: func(src *MockBasedRunSource) {
				src.On("Log", mock.Anything, testRun, done, mock.Anything).Return("", errBoom)
			},
			wantErr: errBoom,
		},
		{
			name:    "a scenario with no folder",
			dir:     func(*testing.T) string { return "" },
			setup:   func(*MockBasedRunSource) {},
			wantErr: errNoFolder,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			src := newSource(t)
			tt.setup(src)
			x := New[int64]("acme", newLocator(t), src, newFolder(tt.dir(t)), WithLogLimit(limit))
			contains := func(r io.Reader) (bool, error) { return workspace.Contains(r, "built ok") }

			// Act
			got, err := x.readLog(t.Context(), testRun, done, contains)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, got)
			if tt.wantErr != nil {
				assert.ErrorContains(t, err, tt.wantMsg)
			}
		})
	}
}

func TestExpectationsReadLogKeepsNoFile(t *testing.T) {
	// Arrange
	dir := t.TempDir()
	done := Job{Name: "build", Status: service.StatusSucceeded}
	src := newSource(t)
	var written string
	src.On("Log", mock.Anything, testRun, done, mock.Anything).Return(func(w io.Writer) error {
		files, err := os.ReadDir(dir)
		require.NoError(t, err)
		require.Len(t, files, 1, "the log is written to one file in the scenario's folder")
		written = filepath.Join(dir, files[0].Name())
		_, err = io.WriteString(w, "built ok")
		return err
	})
	x := New[int64]("acme", newLocator(t), src, newFolder(dir))

	// Act
	got, err := x.readLog(t.Context(), testRun, done, func(r io.Reader) (bool, error) { return workspace.Contains(r, "built ok") })

	// Assert
	require.NoError(t, err)
	assert.True(t, got)
	assert.NoFileExists(t, written, "the log is removed once read")
}

func asTextSentence(sentence func(Expectations[int64], context.Context, string, *regexp.Regexp) error) func(Expectations[int64], context.Context, string, string) error {
	return func(x Expectations[int64], ctx context.Context, job, text string) error {
		return sentence(x, ctx, job, regexp.MustCompile(text))
	}
}

func TestExpectationsWithoutStatuses(t *testing.T) {
	errNoCancel := errors.New("acme: no CANCELED")
	tests := []struct {
		name    string
		expect  func(context.Context, Expectations[int64]) error
		wantErr error
	}{
		{"the workflow status", func(ctx context.Context, x Expectations[int64]) error {
			return x.WorkflowStatusShouldBe(ctx, "CANCELED")
		}, errNoCancel},
		{"a job status", func(ctx context.Context, x Expectations[int64]) error {
			return x.JobStatusShouldBe(ctx, "build", "CANCELED")
		}, errNoCancel},
		{"a jobs table", func(ctx context.Context, x Expectations[int64]) error {
			return x.JobsShouldBe(ctx, []service.JobRow{{Name: "build", Status: service.StatusCanceled}})
		}, errNoCancel},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			// No expectation is set: the status fails before the source is read.
			src := newSource(t)
			x := newExpectations(t, src, WithoutStatuses(errNoCancel, service.StatusCanceled))

			// Act
			err := tt.expect(t.Context(), x)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			src.AssertExpectations(t)
		})
	}
}

func TestExpectationsWorkflowShouldBeTriggered(t *testing.T) {
	errNotYet := watch.NotYet("no workflow found yet")
	errAmbiguous := errors.New("acme: more than one workflow matches")
	tests := []struct {
		name     string
		sentence func(Expectations[int64], context.Context) error
		looks    []error
		wantErr  error
		wantMsg  string
	}{
		{name: "a run appears", sentence: Expectations[int64].WorkflowShouldBeTriggered, looks: []error{errNotYet, nil}},
		{name: "no run appears", sentence: Expectations[int64].WorkflowShouldBeTriggered, looks: []error{errNotYet}, wantErr: watch.ErrExpired, wantMsg: "acme: watch: expired: context deadline exceeded: no workflow found yet"},
		{name: "the locator fails", sentence: Expectations[int64].WorkflowShouldBeTriggered, looks: []error{errAmbiguous}, wantErr: errAmbiguous, wantMsg: "acme: more than one workflow matches"},
		{name: "none, and no run appears", sentence: Expectations[int64].NoWorkflowShouldBeTriggered, looks: []error{errNotYet}},
		{name: "none, but a run appears", sentence: Expectations[int64].NoWorkflowShouldBeTriggered, looks: []error{errNotYet, nil}, wantErr: ErrNotMet, wantMsg: "acme: expectation not met: run 901 was triggered"},
		{name: "none, but the locator fails", sentence: Expectations[int64].NoWorkflowShouldBeTriggered, looks: []error{errAmbiguous}, wantErr: errAmbiguous, wantMsg: "acme: more than one workflow matches"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, ctx context.Context) {
				// Arrange
				l := &MockBasedRunLocator{}
				l.Test(t)
				t.Cleanup(func() { l.AssertExpectations(t) })
				l.On("RequireRun").Return(nil)
				look := sequence(tt.looks...)
				l.On("CurrentRun", mock.Anything).Return(func() (int64, error) { return testRun, look() })
				x := New[int64]("acme", l, newSource(t), newFolder(t.TempDir()))

				// Act
				err := tt.sentence(x, ctx)

				// Assert
				require.ErrorIs(t, err, tt.wantErr)
				if tt.wantErr != nil {
					assert.EqualError(t, err, tt.wantMsg)
				}
			})
		})
	}
}

func TestExpectationsWorkflowShouldBeTriggeredRequiresARun(t *testing.T) {
	tests := []struct {
		name     string
		sentence func(Expectations[int64], context.Context) error
	}{
		{name: "a workflow", sentence: Expectations[int64].WorkflowShouldBeTriggered},
		{name: "no workflow", sentence: Expectations[int64].NoWorkflowShouldBeTriggered},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			l := newLocatorWithoutProject(t)
			x := New[int64]("acme", l, newSource(t), newFolder(t.TempDir()))

			// Act
			err := tt.sentence(x, t.Context())

			// Assert
			require.ErrorIs(t, err, errNoProject)
			l.AssertNotCalled(t, "CurrentRun", mock.Anything)
		})
	}
}

func TestExpectationsReadTheLocatedRun(t *testing.T) {
	inBubble(t, func(t *testing.T, ctx context.Context) {
		// Arrange
		l := &MockBasedRunLocator{}
		l.Test(t)
		t.Cleanup(func() { l.AssertExpectations(t) })
		l.On("RequireRun").Return(nil)
		l.On("CurrentRun", mock.Anything).Return(int64(0), watch.NotYet("no workflow found yet")).Once()
		l.On("CurrentRun", mock.Anything).Return(testRun, nil)
		src := newSource(t)
		src.On("Run", mock.Anything, testRun).Return(Run{Status: service.StatusSucceeded}, nil).Once()
		x := New[int64]("acme", l, src, newFolder(t.TempDir()))

		// Act
		err := x.WorkflowStatusShouldBe(ctx, "SUCCEEDED")

		// Assert
		require.NoError(t, err)
		src.AssertExpectations(t)
	})
}

func TestExpectationsWithPoll(t *testing.T) {
	errNotYet := watch.NotYet("no workflow found yet")
	tests := []struct {
		name      string
		sentence  func(Expectations[int64], context.Context) error
		locate    []error
		runs      []Run
		wantCalls []time.Duration
	}{
		{
			name: "a status is read at the polled intervals",
			sentence: func(x Expectations[int64], ctx context.Context) error {
				return x.WorkflowStatusShouldBe(ctx, service.StatusSucceeded)
			},
			runs:      []Run{{Status: service.StatusRunning}, {Status: service.StatusRunning}, {Status: service.StatusRunning}, {Status: service.StatusSucceeded}},
			wantCalls: []time.Duration{0, time.Second, 3 * time.Second, 7 * time.Second},
		},
		{
			name:      "a workflow is looked for at the polled intervals",
			sentence:  Expectations[int64].WorkflowShouldBeTriggered,
			locate:    []error{errNotYet, errNotYet, errNotYet, nil},
			wantCalls: []time.Duration{0, time.Second, 3 * time.Second, 7 * time.Second},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, ctx context.Context) {
				// Arrange
				start := time.Now()
				var calls []time.Duration
				l := &MockBasedRunLocator{}
				l.Test(t)
				t.Cleanup(func() { l.AssertExpectations(t) })
				l.On("RequireRun").Return(nil)
				locate := sequence(append(tt.locate, nil)...)
				l.On("CurrentRun", mock.Anything).Return(func() (int64, error) {
					calls = append(calls, time.Since(start))
					return testRun, locate()
				})
				src := newSource(t)
				for _, r := range tt.runs {
					src.On("Run", mock.Anything, testRun).Return(r, nil).Once()
				}
				x := New[int64]("acme", l, src, newFolder(t.TempDir()), WithPoll(time.Second, 5*time.Second))

				// Act
				err := tt.sentence(x, ctx)

				// Assert
				require.NoError(t, err)
				assert.Equal(t, tt.wantCalls, calls)
			})
		})
	}
}
