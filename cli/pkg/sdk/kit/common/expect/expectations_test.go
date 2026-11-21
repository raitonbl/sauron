package expect

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/pkg/sdk/kit/common/watch"
	"github.com/delfimarime/hecate/cli/pkg/sdk/workflow"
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
				err := x.WorkflowShouldTakeAtMost(ctx, "5m")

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
		name    string
		negated bool
		polls   [][]Job
		wantErr error
	}{
		{name: "the job appears", polls: [][]Job{nil, {{Name: "build"}}}},
		{name: "the job never appears", polls: [][]Job{{{Name: "lint"}}}, wantErr: watch.ErrExpired},
		{name: "negated, no such job", negated: true, polls: [][]Job{{{Name: "lint"}}}},
		{name: "negated, the job exists", negated: true, polls: [][]Job{{{Name: "build: [a]"}}}, wantErr: ErrNotMet},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, ctx context.Context) {
				// Arrange
				x := New("acme", &pollingSource{MockBasedSource: newSource(), polls: tt.polls})
				if tt.negated {
					x = x.Negated()
				}

				// Act
				err := x.JobShouldExist(ctx, "build")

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
		name    string
		negated bool
		job     Job
		log     string
		wantErr error
	}{
		{name: "the log contains it", job: running, log: "built ok"},
		{name: "finished without it", job: done, log: "failed", wantErr: ErrNotMet},
		{name: "never finishes without it", job: running, log: "building", wantErr: watch.ErrExpired},
		{name: "negated, finished without it", negated: true, job: done, log: "failed"},
		{name: "negated, the log contains it", negated: true, job: running, log: "built ok", wantErr: ErrNotMet},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, ctx context.Context) {
				// Arrange
				src := newSource()
				src.On("Jobs", mock.Anything, false).Return([]Job{tt.job}, nil)
				src.On("Log", mock.Anything, tt.job).Return(tt.log, nil)
				x := New("acme", src)
				if tt.negated {
					x = x.Negated()
				}

				// Act
				err := x.JobLogShouldContain(ctx, "build", "built ok")

				// Assert
				require.ErrorIs(t, err, tt.wantErr)
			})
		})
	}
}

func TestExpectationsNegatedLeavesThePositiveForm(t *testing.T) {
	// Arrange
	x := New("acme", newSource())

	// Act
	n := x.Negated()

	// Assert
	assert.True(t, n.negated)
	assert.False(t, x.negated)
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
