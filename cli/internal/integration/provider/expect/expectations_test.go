package expect

import (
	"context"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/internal/integration/provider"
	"github.com/delfimarime/hecate/plugin-sdk/pkg/watch"
)

const testRun int64 = 901

var errNoProject = errors.New("acme: no project")

// newSource returns a source with jobs matched by member.
func newSource() *MockBasedSource {
	src := &MockBasedSource{}
	src.On("Match", mock.Anything, mock.Anything).Return(member).Maybe()
	return src
}

// newLocator returns a locator that has located testRun.
func newLocator() *MockBasedLocator {
	l := &MockBasedLocator{}
	l.On("Require").Return(nil).Maybe()
	l.On("Current", mock.Anything).Return(testRun, nil).Maybe()
	return l
}

// newExpectations returns the expectations of testRun, read through src.
func newExpectations(src Source[int64], opts ...Option) Expectations[int64] {
	return New[int64]("acme", newLocator(), src, opts...)
}

// noProject returns a locator that can never find a run.
func noProject() *MockBasedLocator {
	l := &MockBasedLocator{}
	l.On("Require").Return(errNoProject)
	return l
}

func TestExpectationsWorkflowStatusShouldBe(t *testing.T) {
	tests := []struct {
		name    string
		run     Run
		want    provider.Status
		wantErr error
	}{
		{name: "the status is reached", run: Run{Status: provider.StatusSucceeded}, want: provider.StatusSucceeded},
		{name: "another final status", run: Run{Status: provider.StatusFailed}, want: provider.StatusSucceeded, wantErr: provider.ErrUnexpectedStatus},
		{name: "a status with no equivalent", run: Run{StatusErr: errNoEquivalent}, want: provider.StatusSucceeded, wantErr: errNoEquivalent},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, ctx context.Context) {
				// Arrange
				src := newSource()
				src.On("Run", mock.Anything, testRun).Return(tt.run, nil).Maybe()
				x := newExpectations(src)

				// Act
				err := x.WorkflowStatusShouldBe(ctx, tt.want)

				// Assert
				require.ErrorIs(t, err, tt.wantErr)
				if err != nil {
					assert.ErrorContains(t, err, "acme: ")
				}
			})
		})
	}
}

func TestExpectationsWorkflowShouldTake(t *testing.T) {
	tests := []struct {
		name    string
		run     Run
		wantErr error
	}{
		{name: "within the bound", run: Run{Status: provider.StatusSucceeded, Duration: 4 * time.Minute}},
		{name: "over the bound", run: Run{Status: provider.StatusSucceeded, Duration: 6 * time.Minute}, wantErr: ErrNotMet},
		{name: "never finishes", run: Run{Status: provider.StatusRunning}, wantErr: watch.ErrExpired},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, ctx context.Context) {
				// Arrange
				src := newSource()
				src.On("Run", mock.Anything, testRun).Return(tt.run, nil)
				x := newExpectations(src)

				// Act
				err := x.WorkflowShouldTakeAtMost(ctx, 5*time.Minute)

				// Assert
				require.ErrorIs(t, err, tt.wantErr)
			})
		})
	}
}

func TestExpectationsRequireFailsAtOnce(t *testing.T) {
	// Arrange
	src := &MockBasedSource{}
	x := New[int64]("acme", noProject(), src)

	// Act
	err := x.JobStatusShouldBe(t.Context(), "build", "SUCCEEDED")

	// Assert
	require.ErrorIs(t, err, errNoProject)
	src.AssertNotCalled(t, "Jobs", mock.Anything, mock.Anything)
}

func TestExpectationsJobsShouldBe(t *testing.T) {
	stages := errors.New("acme: jobs have no stage")
	tests := []struct {
		name          string
		opts          []Option
		rows          []provider.JobRow
		jobs          []Job
		wantWithStart bool
		wantErr       error
	}{
		{name: "the table holds", rows: []provider.JobRow{{Name: "lint", Status: provider.StatusSucceeded}}, jobs: []Job{{Name: "lint", Status: provider.StatusSucceeded}}},
		{name: "a start column reads the start", rows: []provider.JobRow{{Name: "lint", Start: provider.StartAuto}}, jobs: []Job{{Name: "lint", Start: provider.StartAuto}}, wantWithStart: true},
		{name: "a stage on a provider without stages", opts: []Option{WithoutStages(stages)}, rows: []provider.JobRow{{Name: "lint", Stage: "check"}}, wantErr: stages},
		{name: "no stage on a provider without stages", opts: []Option{WithoutStages(stages)}, rows: []provider.JobRow{{Name: "lint"}}, jobs: []Job{{Name: "lint"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, ctx context.Context) {
				// Arrange
				src := newSource()
				src.On("Jobs", mock.Anything, testRun, tt.wantWithStart).Return(tt.jobs, nil).Maybe()
				x := newExpectations(src, tt.opts...)

				// Act
				err := x.JobsShouldBeExactly(ctx, tt.rows)

				// Assert
				require.ErrorIs(t, err, tt.wantErr)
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
	}{
		{name: "the job appears", sentence: Expectations[int64].JobShouldExist, polls: [][]Job{nil, {{Name: "build"}}}},
		{name: "the job never appears", sentence: Expectations[int64].JobShouldExist, polls: [][]Job{{{Name: "lint"}}}, wantErr: watch.ErrExpired},
		{name: "no job, and there is none", sentence: Expectations[int64].NoJobShouldExist, polls: [][]Job{{{Name: "lint"}}}},
		{name: "no job, but it exists", sentence: Expectations[int64].NoJobShouldExist, polls: [][]Job{{{Name: "build: [a]"}}}, wantErr: ErrNotMet},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, ctx context.Context) {
				// Arrange
				x := newExpectations(&pollingSource{MockBasedSource: newSource(), polls: tt.polls})

				// Act
				err := tt.sentence(x, ctx, "build")

				// Assert
				require.ErrorIs(t, err, tt.wantErr)
			})
		})
	}
}

// pollingSource answers each read of the jobs with the next poll, then the last one.
type pollingSource struct {
	*MockBasedSource
	polls [][]Job
	n     int
}

func (p *pollingSource) Jobs(context.Context, int64, bool) ([]Job, error) {
	jobs := p.polls[min(p.n, len(p.polls)-1)]
	p.n++
	return jobs, nil
}

func TestExpectationsJobLogShould(t *testing.T) {
	done := Job{Name: "build", Status: provider.StatusSucceeded}
	running := Job{Name: "build", Status: provider.StatusRunning}
	tests := []struct {
		name     string
		sentence func(Expectations[int64], context.Context, string, string) error
		job      Job
		log      string
		wantErr  error
	}{
		{name: "contain: the log contains it", sentence: Expectations[int64].JobLogShouldContain, job: running, log: "built ok"},
		{name: "contain: finished without it", sentence: Expectations[int64].JobLogShouldContain, job: done, log: "failed", wantErr: ErrNotMet},
		{name: "contain: never finishes without it", sentence: Expectations[int64].JobLogShouldContain, job: running, log: "building", wantErr: watch.ErrExpired},
		{name: "not contain: finished without it", sentence: Expectations[int64].JobLogShouldNotContain, job: done, log: "failed"},
		{name: "not contain: the log contains it", sentence: Expectations[int64].JobLogShouldNotContain, job: running, log: "built ok", wantErr: ErrNotMet},
		{name: "not contain: never finishes", sentence: Expectations[int64].JobLogShouldNotContain, job: running, log: "building", wantErr: watch.ErrExpired},
		{name: "match: the log matches", sentence: matching(Expectations[int64].JobLogShouldMatch), job: running, log: "built ok"},
		{name: "match: finished without it", sentence: matching(Expectations[int64].JobLogShouldMatch), job: done, log: "failed", wantErr: ErrNotMet},
		{name: "not match: finished without it", sentence: matching(Expectations[int64].JobLogShouldNotMatch), job: done, log: "failed"},
		{name: "not match: the log matches", sentence: matching(Expectations[int64].JobLogShouldNotMatch), job: running, log: "built ok", wantErr: ErrNotMet},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, ctx context.Context) {
				// Arrange
				src := newSource()
				src.On("Jobs", mock.Anything, testRun, false).Return([]Job{tt.job}, nil)
				src.On("Log", mock.Anything, testRun, tt.job).Return(tt.log, nil)
				x := newExpectations(src)

				// Act
				err := tt.sentence(x, ctx, "build", "built ok")

				// Assert
				require.ErrorIs(t, err, tt.wantErr)
			})
		})
	}
}

// matching adapts a regexp sentence to the text one: it compiles the text.
func matching(sentence func(Expectations[int64], context.Context, string, *regexp.Regexp) error) func(Expectations[int64], context.Context, string, string) error {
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
			return x.JobsShouldBe(ctx, []provider.JobRow{{Name: "build", Status: provider.StatusCanceled}})
		}, errNoCancel},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			// No expectation is set: the status fails before the source is read.
			src := &MockBasedSource{}
			x := newExpectations(src, WithoutStatuses(errNoCancel, provider.StatusCanceled))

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
	}{
		{name: "a run appears", sentence: Expectations[int64].WorkflowShouldBeTriggered, looks: []error{errNotYet, nil}},
		{name: "no run appears", sentence: Expectations[int64].WorkflowShouldBeTriggered, looks: []error{errNotYet}, wantErr: watch.ErrExpired},
		{name: "the locator fails", sentence: Expectations[int64].WorkflowShouldBeTriggered, looks: []error{errAmbiguous}, wantErr: errAmbiguous},
		{name: "none, and no run appears", sentence: Expectations[int64].NoWorkflowShouldBeTriggered, looks: []error{errNotYet}},
		{name: "none, but a run appears", sentence: Expectations[int64].NoWorkflowShouldBeTriggered, looks: []error{errNotYet, nil}, wantErr: ErrNotMet},
		{name: "none, but the locator fails", sentence: Expectations[int64].NoWorkflowShouldBeTriggered, looks: []error{errAmbiguous}, wantErr: errAmbiguous},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, ctx context.Context) {
				// Arrange
				l := &MockBasedLocator{}
				l.On("Require").Return(nil)
				n := 0
				l.On("Current", mock.Anything).Return(func() (int64, error) {
					err := tt.looks[min(n, len(tt.looks)-1)]
					n++
					return testRun, err
				})
				x := New[int64]("acme", l, &MockBasedSource{})

				// Act
				err := tt.sentence(x, ctx)

				// Assert
				require.ErrorIs(t, err, tt.wantErr)
				if tt.wantErr != nil {
					assert.ErrorContains(t, err, "acme: ")
				}
				if errors.Is(tt.wantErr, watch.ErrExpired) {
					assert.ErrorContains(t, err, "no workflow found yet")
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
			l := noProject()
			x := New[int64]("acme", l, &MockBasedSource{})

			// Act
			err := tt.sentence(x, t.Context())

			// Assert
			require.ErrorIs(t, err, errNoProject)
			l.AssertNotCalled(t, "Current", mock.Anything)
		})
	}
}

func TestExpectationsReadTheLocatedRun(t *testing.T) {
	inBubble(t, func(t *testing.T, ctx context.Context) {
		// Arrange
		l := &MockBasedLocator{}
		l.On("Require").Return(nil)
		l.On("Current", mock.Anything).Return(int64(0), watch.NotYet("no workflow found yet")).Once()
		l.On("Current", mock.Anything).Return(testRun, nil)
		src := newSource()
		src.On("Run", mock.Anything, testRun).Return(Run{Status: provider.StatusSucceeded}, nil).Once()
		x := New[int64]("acme", l, src)

		// Act
		err := x.WorkflowStatusShouldBe(ctx, "SUCCEEDED")

		// Assert
		require.NoError(t, err)
		src.AssertExpectations(t)
	})
}
