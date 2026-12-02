package usecase

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"testing"
	"time"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/execution/model"
	servicemock "github.com/raitonbl/sauron/cli/internal/execution/service/mock"
)

const (
	testTraceID  = "4bf92f3577b34da6a3ce929d0e0e4736"
	testRootSpan = "cccccccccccccccc"
	testStepSpan = "aaaaaaaaaaaaaaaa"
	testMidSpan  = "bbbbbbbbbbbbbbbb"
	testHTTPSpan = "dddddddddddddddd"
	testHTTPURL  = "https://gitlab.example/api/v4/projects/1"
)

// One OTLP JSON line holding one span; an int attribute is written as intValue.
func spanLine(spanID, parentID string, start, end time.Time, attrs map[string]any) string {
	attributes := make([]map[string]any, 0, len(attrs))
	for k, v := range attrs {
		value := map[string]any{"stringValue": fmt.Sprint(v)}
		if n, ok := v.(int); ok {
			value = map[string]any{"intValue": strconv.Itoa(n)}
		}
		attributes = append(attributes, map[string]any{"key": k, "value": value})
	}
	span := map[string]any{
		"traceId":           testTraceID,
		"spanId":            spanID,
		"parentSpanId":      parentID,
		"name":              "span " + spanID,
		"startTimeUnixNano": strconv.FormatInt(start.UnixNano(), 10),
		"endTimeUnixNano":   strconv.FormatInt(end.UnixNano(), 10),
		"attributes":        attributes,
	}
	line := map[string]any{"resourceSpans": []any{map[string]any{"scopeSpans": []any{map[string]any{"spans": []any{span}}}}}}
	data, err := json.Marshal(line)
	if err != nil {
		panic(err)
	}
	return string(data) + "\n"
}

func httpSpan(spanID, parentID, url string, startMillis int, status int) string {
	attrs := map[string]any{"http.request.method": "GET", "url.full": url}
	if status != 0 {
		attrs["http.response.status_code"] = status
	}
	start := atSecond(2).Add(time.Duration(startMillis) * time.Millisecond)
	return spanLine(spanID, parentID, start, start.Add(445*time.Millisecond), attrs)
}

func plainSpan(spanID, parentID string) string {
	return spanLine(spanID, parentID, atSecond(1), atSecond(3), nil)
}

// Scenario A started with both steps finished; step 1's span is testStepSpan.
func scenarioWithTwoSteps(t *testing.T) []model.Event {
	t.Helper()
	_, scenarios := startedRunOfTwoScenarios(t)
	a := scenarios[0]
	return []model.Event{
		model.ScenarioStartedEvent{Scenario: a, TraceID: testTraceID, At: atSecond(1)},
		model.StepStartedEvent{Scenario: a, Index: 0, SpanID: "eeeeeeeeeeeeeeee", At: atSecond(1)},
		model.StepFinishedEvent{Scenario: a, Index: 0, Status: model.StepStatusPassed, At: atSecond(2)},
		model.StepStartedEvent{Scenario: a, Index: 1, SpanID: testStepSpan, At: atSecond(2)},
		model.StepFinishedEvent{Scenario: a, Index: 1, Status: model.StepStatusPassed, At: atSecond(3)},
	}
}

func assertTraceRequests(t *testing.T, got *Trace, wantRequestsPerStep []int, wantTopLevelURLs []string) {
	t.Helper()
	require.Len(t, got.Step, len(wantRequestsPerStep))
	for i, n := range wantRequestsPerStep {
		assert.Len(t, got.Step[i].Request, n, "step %d", i)
	}
	top := make([]string, 0, len(got.Request))
	for _, request := range got.Request {
		top = append(top, request.URL)
	}
	if wantTopLevelURLs == nil {
		wantTopLevelURLs = []string{}
	}
	assert.Equal(t, wantTopLevelURLs, top)
}

func TestStripURLSecrets(t *testing.T) {
	tests := []struct {
		raw  string
		want string
	}{
		{raw: "https://gitlab.example/api/v4/projects?private_token=s3cr3t&x=1", want: "https://gitlab.example/api/v4/projects"},
		{raw: "https://user:pw@host/p#frag", want: "https://host/p"},
		{raw: "https://host/p", want: "https://host/p"},
		{raw: "://bad?token=1", want: "://bad"},
		{raw: "https://oauth2:tok%zz@host/p", want: "https://host/p"},
		{raw: "https://oauth2:tok%zz@host/p?private_token=s3cr3t#f", want: "https://host/p"},
		{raw: "https://a@b:tok%zz@host", want: "https://host"},
		{raw: "oauth2:tok%zz@host/p", want: "host/p"},
		{raw: "https://host/p%zz@q", want: "https://host/p%zz@q"},
		{raw: "", want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.raw, func(t *testing.T) {
			// Arrange
			raw := tt.raw

			// Act
			got := otlpSpan{}.stripURLSecrets(raw)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestReadScenarioTraceUseCase(t *testing.T) {
	tests := []struct {
		name                string
		view                viewArrangement
		file                *string
		scenarioID          string
		ctx                 func(t *testing.T) context.Context
		assertErr           func(t *testing.T, err error)
		wantRequestsPerStep []int
		wantTopLevelURLs    []string
		assert              func(t *testing.T, got *Trace)
	}{
		{
			name:                "no file",
			ctx:                 (*testing.T).Context,
			assertErr:           noError,
			view:                expectView,
			wantRequestsPerStep: []int{0, 0},
			assert: func(t *testing.T, got *Trace) {
				assert.Equal(t, testTraceID, got.TraceID)
				assert.Equal(t, atSecond(1), got.StartDate)
				assert.Equal(t, 0, got.Step[0].Index)
				assert.Equal(t, "When", got.Step[0].Keyword)
				assert.Equal(t, "a commit is pushed", got.Step[0].Text)
				assert.Equal(t, "PASSED", got.Step[0].State)
				assert.Equal(t, atSecond(1), got.Step[0].StartDate)
				assert.Equal(t, int64(1000), got.Step[0].DurationMillis)
				assert.NotContains(t, jsonObject(t, got), "request")
			},
		},
		{
			name:                "request under its step",
			ctx:                 (*testing.T).Context,
			assertErr:           noError,
			view:                expectView,
			file:                new(httpSpan(testHTTPSpan, testStepSpan, testHTTPURL, 0, 404)),
			wantRequestsPerStep: []int{0, 1},
			assert: func(t *testing.T, got *Trace) {
				want := TraceHTTPRequest{Method: "GET", URL: testHTTPURL, Status: 404, StartDate: atSecond(2), DurationMillis: 445}
				assert.Equal(t, want, got.Step[1].Request[0])
				assert.Equal(t, time.UTC, got.Step[1].Request[0].StartDate.Location())
			},
		},
		{
			name:                "request under a nested span",
			ctx:                 (*testing.T).Context,
			assertErr:           noError,
			view:                expectView,
			file:                new(httpSpan(testHTTPSpan, testMidSpan, testHTTPURL, 0, 200) + plainSpan(testMidSpan, testStepSpan)),
			wantRequestsPerStep: []int{0, 1},
		},
		{
			name:                "ancestor not written yet",
			ctx:                 (*testing.T).Context,
			assertErr:           noError,
			view:                expectView,
			file:                new(httpSpan(testHTTPSpan, testMidSpan, testHTTPURL, 0, 200)),
			wantRequestsPerStep: []int{0, 0},
			wantTopLevelURLs:    []string{testHTTPURL},
		},
		{
			name:                "request outside any step",
			ctx:                 (*testing.T).Context,
			assertErr:           noError,
			view:                expectView,
			file:                new(plainSpan(testRootSpan, "") + httpSpan(testHTTPSpan, testRootSpan, testHTTPURL, 0, 200)),
			wantRequestsPerStep: []int{0, 0},
			wantTopLevelURLs:    []string{testHTTPURL},
		},
		{
			name:                "query string stripped",
			ctx:                 (*testing.T).Context,
			assertErr:           noError,
			view:                expectView,
			file:                new(httpSpan(testHTTPSpan, testStepSpan, "https://x.example/a?token=s3cr3t", 0, 200)),
			wantRequestsPerStep: []int{0, 1},
			assert: func(t *testing.T, got *Trace) {
				assert.Equal(t, "https://x.example/a", got.Step[1].Request[0].URL)
				data, err := json.Marshal(got)
				require.NoError(t, err)
				assert.NotContains(t, string(data), "s3cr3t")
			},
		},
		{
			name:                "no status yet",
			ctx:                 (*testing.T).Context,
			assertErr:           noError,
			view:                expectView,
			file:                new(httpSpan(testHTTPSpan, testStepSpan, testHTTPURL, 0, 0)),
			wantRequestsPerStep: []int{0, 1},
			assert: func(t *testing.T, got *Trace) {
				request := jsonObject(t, got.Step[1].Request[0])
				assert.NotContains(t, request, "status")
				assert.Contains(t, request, "duration")
			},
		},
		{
			name:                "ordered",
			ctx:                 (*testing.T).Context,
			assertErr:           noError,
			view:                expectView,
			file:                new(httpSpan("1111111111111111", "", "https://x.example/late", 300, 200) + httpSpan("2222222222222222", "", "https://x.example/early", 100, 200)),
			wantRequestsPerStep: []int{0, 0},
			wantTopLevelURLs:    []string{"https://x.example/early", "https://x.example/late"},
		},
		{
			name:                "garbage and half lines",
			ctx:                 (*testing.T).Context,
			assertErr:           noError,
			view:                expectView,
			file:                new("not json\n" + httpSpan(testHTTPSpan, "", testHTTPURL, 0, 200) + `{"resourceSpans":[`),
			wantRequestsPerStep: []int{0, 0},
			wantTopLevelURLs:    []string{testHTTPURL},
		},
		{
			name:                "parent cycle",
			ctx:                 (*testing.T).Context,
			assertErr:           noError,
			view:                expectView,
			file:                new(plainSpan(testMidSpan, testRootSpan) + plainSpan(testRootSpan, testMidSpan) + httpSpan(testHTTPSpan, testMidSpan, testHTTPURL, 0, 200)),
			wantRequestsPerStep: []int{0, 0},
			wantTopLevelURLs:    []string{testHTTPURL},
		},
		{name: "a cancelled context", view: expectView, file: new(plainSpan(testMidSpan, testRootSpan)), ctx: cancelledContext, assertErr: isError(context.Canceled)},
		{name: "unknown execution", ctx: (*testing.T).Context, view: expectNoExecution, assertErr: refusedAs(appusecase.ErrorKindNotFound)},
		{name: "unknown scenario", ctx: (*testing.T).Context, view: expectView, scenarioID: unknownID, assertErr: refusedAs(appusecase.ErrorKindNotFound)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			started, _ := startedRunOfTwoScenarios(t)
			reportDirectory := t.TempDir()
			writeScenarioFile(t, reportDirectory, testScenarioADir, "traces.jsonl", tt.file)
			executions := &servicemock.MockBasedExecutionService{}
			events := append([]model.Event{started}, scenarioWithTwoSteps(t)...)
			tt.view(executions, testExecutionID, viewedSnapshot(reportDirectory), events...)
			req := ReadScenarioTraceRequest{
				ExecutionID: testExecutionID,
				ScenarioID:  cmp.Or(tt.scenarioID, testScenarioA),
			}
			uc := newReadScenarioTraceUseCase(executions)

			// Act
			got, err := uc.Execute(tt.ctx(t), req)

			// Assert
			assertOnlyViewed(t, executions, 1)
			tt.assertErr(t, err)
			if err != nil {
				return
			}
			assertTraceRequests(t, got, tt.wantRequestsPerStep, tt.wantTopLevelURLs)
			if tt.assert != nil {
				tt.assert(t, got)
			}
		})
	}
}

func TestTraceSkeletonOf(t *testing.T) {
	// Arrange
	at := time.Date(2026, 11, 28, 11, 0, 1, 0, time.FixedZone("CET", 3600))
	s := model.ScenarioState{
		TraceID:   "t1",
		StartDate: at,
		Duration:  3 * time.Second,
		Steps: []model.StepState{
			{Index: 0, Keyword: "Given ", Text: "a", State: model.StatePassed, StartDate: at, Duration: time.Second, SpanID: "s1"},
			{Index: 1, Keyword: "When ", Text: "b", State: model.StateFailed, StartDate: at.Add(time.Second), Duration: 2 * time.Second, SpanID: "s2"},
			{Index: 2, Keyword: "Then ", Text: "c"},
		},
	}

	// Act
	trace, stepOfSpan := (&readScenarioTraceUseCase{}).traceSkeletonOf(s)

	// Assert
	assert.Equal(t, &Trace{
		TraceID:        "t1",
		StartDate:      at.UTC(),
		DurationMillis: 3000,
		Step: []TraceStep{
			{Index: 0, Keyword: "Given ", Text: "a", State: string(model.StatePassed), StartDate: at.UTC(), DurationMillis: 1000},
			{Index: 1, Keyword: "When ", Text: "b", State: string(model.StateFailed), StartDate: at.Add(time.Second).UTC(), DurationMillis: 2000},
		},
	}, trace)
	assert.Equal(t, time.UTC, trace.StartDate.Location())
	assert.Equal(t, map[string]int{"s1": 0, "s2": 1}, stepOfSpan)
}
