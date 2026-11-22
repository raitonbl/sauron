package expect

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/internal/kit/watch"
	"github.com/delfimarime/hecate/cli/internal/workflow"
)

var errNoProject = errors.New("acme: no project")

// newSource returns a source whose workflow exists, with jobs matched by member.
func newSource() *MockBasedSource {
	src := &MockBasedSource{}
	src.On("Require").Return(nil).Maybe()
	src.On("Match", mock.Anything, mock.Anything).Return(member).Maybe()
	return src
}

func TestExpectationsWorkflowStatusShouldBe(t *testing.T) {
	tests := []struct {
		name    string
		run     Run
		want    string
		wantErr error
	}{
		{name: "the status is reached", run: Run{Status: workflow.StatusSucceeded}, want: "SUCCEEDED"},
		{name: "another final status", run: Run{Status: workflow.StatusFailed}, want: "SUCCEEDED", wantErr: workflow.ErrUnexpectedStatus},
		{name: "a status with no equivalent", run: Run{StatusErr: errNoEquivalent}, want: "SUCCEEDED", wantErr: errNoEquivalent},
		{name: "not a status", want: "DONE", wantErr: workflow.ErrUnknownStatus},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, ctx context.Context) {
				// Arrange
				src := newSource()
				src.On("Run", mock.Anything).Return(tt.run, nil).Maybe()
				x := New("acme", src)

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
		{name: "within the bound", run: Run{Status: workflow.StatusSucceeded, Duration: 4 * time.Minute}},
		{name: "over the bound", run: Run{Status: workflow.StatusSucceeded, Duration: 6 * time.Minute}, wantErr: ErrNotMet},
		{name: "never finishes", run: Run{Status: workflow.StatusRunning}, wantErr: watch.ErrExpired},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, ctx context.Context) {
				// Arrange
				src := newSource()
				src.On("Run", mock.Anything).Return(tt.run, nil)
				x := New("acme", src)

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
	src.On("Require").Return(errNoProject)
	x := New("acme", src)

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
		header        []string
		row           []string
		jobs          []Job
		wantWithStart bool
		wantErr       error
	}{
		{name: "the table holds", header: []string{"name", "status"}, row: []string{"lint", "SUCCEEDED"}, jobs: []Job{{Name: "lint", Status: workflow.StatusSucceeded}}},
		{name: "a start column reads the start", header: []string{"name", "start"}, row: []string{"lint", "AUTO"}, jobs: []Job{{Name: "lint", Start: workflow.StartAuto}}, wantWithStart: true},
		{name: "a stage on a provider without stages", opts: []Option{WithoutStages(stages)}, header: []string{"name", "stage"}, row: []string{"lint", "check"}, wantErr: stages},
		{name: "no stage on a provider without stages", opts: []Option{WithoutStages(stages)}, header: []string{"name"}, row: []string{"lint"}, jobs: []Job{{Name: "lint"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, ctx context.Context) {
				// Arrange
				src := newSource()
				src.On("Jobs", mock.Anything, tt.wantWithStart).Return(tt.jobs, nil).Maybe()
				x := New("acme", src, tt.opts...)

				// Act
				err := x.JobsShouldBeExactly(ctx, gherkinTable(tt.header, tt.row))

				// Assert
				require.ErrorIs(t, err, tt.wantErr)
			})
		})
	}
}

func TestExpectationsJobShouldExist(t *testing.T) {
	tests := []struct {
		name     string
		sentence func(Expectations, context.Context, string) error
		polls    [][]Job
		wantErr  error
	}{
		{name: "the job appears", sentence: Expectations.JobShouldExist, polls: [][]Job{nil, {{Name: "build"}}}},
		{name: "the job never appears", sentence: Expectations.JobShouldExist, polls: [][]Job{{{Name: "lint"}}}, wantErr: watch.ErrExpired},
		{name: "no job, and there is none", sentence: Expectations.NoJobShouldExist, polls: [][]Job{{{Name: "lint"}}}},
		{name: "no job, but it exists", sentence: Expectations.NoJobShouldExist, polls: [][]Job{{{Name: "build: [a]"}}}, wantErr: ErrNotMet},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, ctx context.Context) {
				// Arrange
				x := New("acme", &pollingSource{MockBasedSource: newSource(), polls: tt.polls})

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

func (p *pollingSource) Jobs(context.Context, bool) ([]Job, error) {
	jobs := p.polls[min(p.n, len(p.polls)-1)]
	p.n++
	return jobs, nil
}

func TestExpectationsJobLogShould(t *testing.T) {
	done := Job{Name: "build", Status: workflow.StatusSucceeded}
	running := Job{Name: "build", Status: workflow.StatusRunning}
	tests := []struct {
		name     string
		sentence func(Expectations, context.Context, string, string) error
		job      Job
		log      string
		wantErr  error
	}{
		{name: "contain: the log contains it", sentence: Expectations.JobLogShouldContain, job: running, log: "built ok"},
		{name: "contain: finished without it", sentence: Expectations.JobLogShouldContain, job: done, log: "failed", wantErr: ErrNotMet},
		{name: "contain: never finishes without it", sentence: Expectations.JobLogShouldContain, job: running, log: "building", wantErr: watch.ErrExpired},
		{name: "not contain: finished without it", sentence: Expectations.JobLogShouldNotContain, job: done, log: "failed"},
		{name: "not contain: the log contains it", sentence: Expectations.JobLogShouldNotContain, job: running, log: "built ok", wantErr: ErrNotMet},
		{name: "not contain: never finishes", sentence: Expectations.JobLogShouldNotContain, job: running, log: "building", wantErr: watch.ErrExpired},
		{name: "match: the log matches", sentence: Expectations.JobLogShouldMatch, job: running, log: "built ok"},
		{name: "match: finished without it", sentence: Expectations.JobLogShouldMatch, job: done, log: "failed", wantErr: ErrNotMet},
		{name: "not match: finished without it", sentence: Expectations.JobLogShouldNotMatch, job: done, log: "failed"},
		{name: "not match: the log matches", sentence: Expectations.JobLogShouldNotMatch, job: running, log: "built ok", wantErr: ErrNotMet},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, ctx context.Context) {
				// Arrange
				src := newSource()
				src.On("Jobs", mock.Anything, false).Return([]Job{tt.job}, nil)
				src.On("Log", mock.Anything, tt.job).Return(tt.log, nil)
				x := New("acme", src)

				// Act
				err := tt.sentence(x, ctx, "build", "built ok")

				// Assert
				require.ErrorIs(t, err, tt.wantErr)
			})
		})
	}
}

func TestExpectationsJobLogShouldMatchRejectsABadRegex(t *testing.T) {
	tests := []struct {
		name     string
		sentence func(Expectations, context.Context, string, string) error
	}{
		{name: "match", sentence: Expectations.JobLogShouldMatch},
		{name: "not match", sentence: Expectations.JobLogShouldNotMatch},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			x := New("acme", newSource())

			// Act
			err := tt.sentence(x, t.Context(), "build", "(")

			// Assert
			assert.ErrorContains(t, err, `acme: regex "("`)
		})
	}
}

func TestExpectationsWithoutStatuses(t *testing.T) {
	errNoCancel := errors.New("acme: no CANCELED")
	tests := []struct {
		name    string
		expect  func(context.Context, Expectations) error
		wantErr error
	}{
		{"the workflow status", func(ctx context.Context, x Expectations) error { return x.WorkflowStatusShouldBe(ctx, "CANCELED") }, errNoCancel},
		{"a job status", func(ctx context.Context, x Expectations) error { return x.JobStatusShouldBe(ctx, "build", "CANCELED") }, errNoCancel},
		{"a jobs table", func(ctx context.Context, x Expectations) error {
			return x.JobsShouldBe(ctx, gherkinTable([]string{"name", "status"}, []string{"build", "CANCELED"}))
		}, errNoCancel},
		{"an unknown status", func(ctx context.Context, x Expectations) error { return x.WorkflowStatusShouldBe(ctx, "DONE") }, workflow.ErrUnknownStatus},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			// No expectation is set: the status fails before the source is read.
			src := &MockBasedSource{}
			x := New("acme", src, WithoutStatuses(errNoCancel, workflow.StatusCanceled))

			// Act
			err := tt.expect(t.Context(), x)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			src.AssertExpectations(t)
		})
	}
}
