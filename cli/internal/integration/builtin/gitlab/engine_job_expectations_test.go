package gitlab

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gl "gitlab.com/gitlab-org/api/client-go"
	gltest "gitlab.com/gitlab-org/api/client-go/testing"
	"go.uber.org/mock/gomock"

	"github.com/delfimarime/hecate/cli/internal/kit/watch"
	"github.com/delfimarime/hecate/cli/internal/workflow"
)

// expectLogs makes the log of each job ID read as given.
func expectLogs(tc *gltest.TestClient, logs map[int64]string) {
	tc.MockJobs.EXPECT().
		GetTraceFile(testProject.ID, gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ any, id int64, _ ...gl.RequestOptionFunc) (*bytes.Reader, *gl.Response, error) {
			return bytes.NewReader([]byte(logs[id])), &gl.Response{}, nil
		}).
		AnyTimes()
}

func TestEngineJobShouldExist(t *testing.T) {
	build := &gl.Job{ID: 1, Name: "build", Status: "created"}
	tests := []struct {
		name     string
		sentence func(*CI, context.Context, string) error
		polls    [][]*gl.Job
		wantErr  error
	}{
		{name: "the job appears", sentence: (*CI).JobShouldExist, polls: [][]*gl.Job{{}, {build}}},
		{name: "the job never appears", sentence: (*CI).JobShouldExist, polls: [][]*gl.Job{{}}, wantErr: watch.ErrExpired},
		{name: "no job, and it is absent", sentence: (*CI).NoJobShouldExist, polls: [][]*gl.Job{{}}},
		{name: "no job, but it exists", sentence: (*CI).NoJobShouldExist, polls: [][]*gl.Job{{build}}, wantErr: ErrNotMet},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, time.Minute, func(t *testing.T, ctx context.Context) {
				// Arrange
				api, tc := newWorkflowEngine(t)
				expectJobs(tc, tt.polls...)

				// Act
				err := tt.sentence(api, ctx, "build")

				// Assert
				require.ErrorIs(t, err, tt.wantErr)
			})
		})
	}
}

func TestEngineJobStatusShouldBe(t *testing.T) {
	member := func(values, status string) *gl.Job {
		return &gl.Job{Name: "test: [" + values + "]", Status: status}
	}
	tests := []struct {
		name    string
		job     string
		polls   [][]*gl.Job
		wantErr error
	}{
		{name: "the job reaches the status", job: "build", polls: [][]*gl.Job{{{Name: "build", Status: "running"}}, {{Name: "build", Status: "success"}}}},
		{name: "every matrix member reaches it", job: "test", polls: [][]*gl.Job{{member("a", "success"), member("b", "running")}, {member("a", "success"), member("b", "success")}}},
		{name: "a matrix member fails", job: "test", polls: [][]*gl.Job{{member("a", "success"), member("b", "failed")}}, wantErr: workflow.ErrUnexpectedStatus},
		{name: "one matrix member is enough", job: "test[b]", polls: [][]*gl.Job{{member("a", "failed"), member("b", "success")}}},
		{name: "a manual job never triggered", job: "build", polls: [][]*gl.Job{{{Name: "build", Status: "manual"}}}, wantErr: workflow.ErrUnexpectedStatus},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, time.Minute, func(t *testing.T, ctx context.Context) {
				// Arrange
				api, tc := newWorkflowEngine(t)
				expectJobs(tc, tt.polls...)

				// Act
				err := api.JobStatusShouldBe(ctx, tt.job, "SUCCEEDED")

				// Assert
				require.ErrorIs(t, err, tt.wantErr)
			})
		})
	}
}

func TestEngineJobShouldTake(t *testing.T) {
	tests := []struct {
		name    string
		atLeast bool
		polls   [][]*gl.Job
		wantErr error
	}{
		{name: "at most, within the limit", polls: [][]*gl.Job{{{Name: "build", Status: "running"}}, {{Name: "build", Status: "success", Duration: 240.5}}}},
		{name: "at most, over the limit", polls: [][]*gl.Job{{{Name: "build", Status: "success", Duration: 301}}}, wantErr: ErrNotMet},
		{name: "at least, under the limit", atLeast: true, polls: [][]*gl.Job{{{Name: "build", Status: "success", Duration: 30}}}, wantErr: ErrNotMet},
		{name: "a job waiting for a user", polls: [][]*gl.Job{{{Name: "build", Status: "manual"}}}, wantErr: workflow.ErrUnexpectedStatus},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, time.Minute, func(t *testing.T, ctx context.Context) {
				// Arrange
				api, tc := newWorkflowEngine(t)
				expectJobs(tc, tt.polls...)
				sentence := api.JobShouldTakeAtMost
				if tt.atLeast {
					sentence = api.JobShouldTakeAtLeast
				}

				// Act
				err := sentence(ctx, "build", 5*time.Minute)

				// Assert
				require.ErrorIs(t, err, tt.wantErr)
			})
		})
	}
}

func TestEngineJobLogShould(t *testing.T) {
	running := []*gl.Job{{ID: 1, Name: "build", Status: "running"}}
	done := []*gl.Job{{ID: 1, Name: "build", Status: "success"}}
	tests := []struct {
		name     string
		sentence func(*CI, context.Context, string, string) error
		arg      string
		polls    [][]*gl.Job
		log      string
		wantErr  error
	}{
		{name: "contain, the text is there", sentence: (*CI).JobLogShouldContain, arg: "1.2.0", polls: [][]*gl.Job{running}, log: "published 1.2.0"},
		{name: "contain, the job finished without it", sentence: (*CI).JobLogShouldContain, arg: "1.2.0", polls: [][]*gl.Job{running, done}, log: "published 1.1.0", wantErr: ErrNotMet},
		{name: "contain, the job is still running", sentence: (*CI).JobLogShouldContain, arg: "1.2.0", polls: [][]*gl.Job{running}, log: "building", wantErr: watch.ErrExpired},
		{name: "not contain, the job finished without it", sentence: (*CI).JobLogShouldNotContain, arg: "1.2.0", polls: [][]*gl.Job{running, done}, log: "published 1.1.0"},
		{name: "not contain, the text is there", sentence: (*CI).JobLogShouldNotContain, arg: "1.2.0", polls: [][]*gl.Job{running}, log: "published 1.2.0", wantErr: ErrNotMet},
		{name: "match, the log matches", sentence: (*CI).JobLogShouldMatch, arg: `\d+\.2\.\d+`, polls: [][]*gl.Job{done}, log: "published 1.2.0"},
		{name: "not match, the log matches", sentence: (*CI).JobLogShouldNotMatch, arg: `\d+\.2\.\d+`, polls: [][]*gl.Job{done}, log: "published 1.2.0", wantErr: ErrNotMet},
		{name: "a job waiting for a user", sentence: (*CI).JobLogShouldContain, arg: "1.2.0", polls: [][]*gl.Job{{{ID: 1, Name: "build", Status: "manual"}}}, wantErr: workflow.ErrUnexpectedStatus},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, time.Minute, func(t *testing.T, ctx context.Context) {
				// Arrange
				api, tc := newWorkflowEngine(t)
				expectJobs(tc, tt.polls...)
				expectLogs(tc, map[int64]string{1: tt.log})

				// Act
				err := tt.sentence(api, ctx, "build", tt.arg)

				// Assert
				require.ErrorIs(t, err, tt.wantErr)
			})
		})
	}
}

func TestEngineJobLogShouldMatchRejectsARegex(t *testing.T) {
	// Arrange
	api, _ := newWorkflowEngine(t)

	// Act
	err := api.JobLogShouldMatch(t.Context(), "build", "(")

	// Assert
	require.ErrorContains(t, err, `regex "("`)
}

func TestEngineJobShouldHaveArtifacts(t *testing.T) {
	done := []*gl.Job{{ID: 1, Name: "build", Status: "success"}}
	tests := []struct {
		name    string
		table   bool
		polls   [][]*gl.Job
		stored  map[string]bool
		wantErr error
	}{
		{name: "an artifact the job stored", polls: [][]*gl.Job{{{ID: 1, Name: "build", Status: "running"}}, done}, stored: map[string]bool{"dist/app.tgz": true}},
		{name: "an artifact the job did not store", polls: [][]*gl.Job{done}, stored: map[string]bool{}, wantErr: ErrNotMet},
		{name: "every artifact of a table", table: true, polls: [][]*gl.Job{done}, stored: map[string]bool{"dist/app.tgz": true, "report.xml": true}},
		{name: "one artifact of a table missing", table: true, polls: [][]*gl.Job{done}, stored: map[string]bool{"dist/app.tgz": true}, wantErr: ErrNotMet},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, time.Minute, func(t *testing.T, ctx context.Context) {
				// Arrange
				api, tc := newWorkflowEngine(t)
				expectJobs(tc, tt.polls...)
				tc.MockJobs.EXPECT().
					DownloadSingleArtifactsFile(testProject.ID, int64(1), gomock.Any(), gomock.Any()).
					DoAndReturn(func(_ any, _ int64, path string, _ ...gl.RequestOptionFunc) (*bytes.Reader, *gl.Response, error) {
						if tt.stored[path] {
							return bytes.NewReader(nil), &gl.Response{}, nil
						}
						return nil, &gl.Response{}, gl.ErrNotFound
					}).
					AnyTimes()

				// Act
				var err error
				if tt.table {
					err = api.JobShouldHaveTheArtifacts(ctx, "build", gherkinTable([]string{"artifact"}, []string{"dist/app.tgz"}, []string{"report.xml"}))
				} else {
					err = api.JobShouldHaveAnArtifact(ctx, "build", "dist/app.tgz")
				}

				// Assert
				require.ErrorIs(t, err, tt.wantErr)
				if tt.wantErr != nil {
					assert.ErrorContains(t, err, "has no artifact")
				}
			})
		})
	}
}
