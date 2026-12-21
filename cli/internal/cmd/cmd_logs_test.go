package cmd

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var logEpoch = time.Date(2026, 12, 21, 14, 2, 11, 0, time.UTC)

func at(seconds int) string { return clock(logEpoch.Add(time.Duration(seconds) * time.Second)) }

func stamp(seconds int) string {
	return `"` + logEpoch.Add(time.Duration(seconds)*time.Second).Format(time.RFC3339) + `"`
}

// A web API with one execution, release-check, of two scenarios: s1 in the group release, which failed, and s2 in no
// group, which runs until the execution has been read `runs` times, then passes with one more log line. Its event
// stream stays open and sends nothing.
func newLogsAPI(t *testing.T, runs int32) string {
	t.Helper()
	var reads atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		done := reads.Load() >= runs
		state, s2, s2Lines := "RUNNING", `"state":"RUNNING","startDate":`+stamp(10), `[{"time":`+stamp(20)+`,"level":"info","message":"merging"}`
		if done {
			state, s2 = "COMPLETE", `"state":"PASSED","startDate":`+stamp(10)+`,"completionDate":`+stamp(40)
			s2Lines += `,{"time":` + stamp(30) + `,"level":"info","message":"merged"}`
		}
		s2Lines += "]"
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/info":
			_, _ = io.WriteString(w, `{"version":"2.0.0","home":"/h","maximumConcurrency":4,"repository":{},"engine":{}}`)
		case "/api/v1/event":
			w.Header().Set("Content-Type", "text/event-stream")
			w.(http.Flusher).Flush()
			<-r.Context().Done()
		case "/api/v1/execution":
			_, _ = io.WriteString(w, `[{"id":"e1","name":"release-check","path":"/p","project":"cli","scenario":[],"maximumConcurrency":1,"tags":[],"reportDirectory":"/r","state":"`+state+`","creationDate":`+stamp(0)+`,"scenarioCount":{}}]`)
		case "/api/v1/execution/e1":
			reads.Add(1)
			_, _ = io.WriteString(w, `{"id":"e1","name":"release-check","path":"/p","project":"cli","scenario":[],"maximumConcurrency":1,"tags":[],"reportDirectory":"/r","state":"`+state+`","creationDate":`+stamp(0)+`,"scenarioCount":{}}`)
		case "/api/v1/execution/e1/feature":
			_, _ = io.WriteString(w, `[{"id":"f1","path":"pipelines/release.feature","state":"FAILED","scenarioCount":{}},{"id":"f2","path":"merge.feature","state":"RUNNING","scenarioCount":{}}]`)
		case "/api/v1/execution/e1/scenario":
			_, _ = io.WriteString(w, `[{"id":"s1","featureId":"f1","name":"A failed test blocks the release","line":3,"executionGroup":"release","state":"FAILED","startDate":`+stamp(0)+`,"completionDate":`+stamp(5)+`,"stepCount":4,"finishedStepCount":4},`+
				`{"id":"s2","featureId":"f2","name":"Merge train runs in order","line":3,`+s2+`,"stepCount":2,"finishedStepCount":1}]`)
		case "/api/v1/execution/e1/scenario/s1/log":
			w.Header().Set("X-Total-Count", "3")
			_, _ = io.WriteString(w, `[{"time":`+stamp(0)+`,"level":"info","message":"gitlab: pipeline #91851 created"},`+
				`{"time":`+stamp(1)+`,"level":"info","message":"gitlab: job \"test\" finished: SUCCEEDED"},`+
				`{"time":`+stamp(2)+`,"level":"error","message":"step 4 failed: expected FAILED, got SUCCEEDED"}]`)
		case "/api/v1/execution/e1/scenario/s2/log":
			n := strings.Count(s2Lines, `"message"`)
			w.Header().Set("X-Total-Count", strconv.Itoa(n))
			if r.URL.Query().Get("offset") == "1" {
				s2Lines = "[" + s2Lines[strings.Index(s2Lines, `},{`)+2:]
				if n == 1 {
					s2Lines = "[]"
				}
			}
			_, _ = io.WriteString(w, s2Lines)
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"code":"NOT_FOUND","reason":"not found"}`)
		}
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func TestLogs(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{
			name: "one scenario, its last lines",
			args: []string{"-t", "pipelines/release.feature:A failed test blocks the release", "--tail", "2"},
			want: at(1) + "  gitlab: job \"test\" finished: SUCCEEDED\n" + at(2) + "  step 4 failed: expected FAILED, got SUCCEEDED\n",
		},
		{
			name: "several scenarios, each after a header",
			args: []string{"--tail", "1"},
			want: "==> pipelines/release.feature: A failed test blocks the release <==\n" + at(2) + "  step 4 failed: expected FAILED, got SUCCEEDED\n" +
				"==> merge.feature: Merge train runs in order <==\n" + at(20) + "  merging\n",
		},
		{
			name: "-l narrows by group",
			args: []string{"-l", "group=<none>"},
			want: at(20) + "  merging\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			server := newLogsAPI(t, 1000)

			// Act
			r := executeWithErrOut(t, newLogsCmd(build), append([]string{"-e", "release-check", "--server", server}, tt.args...)...)

			// Assert
			require.NoError(t, r.err)
			assert.Equal(t, tt.want, r.out)
		})
	}
}

func TestLogsFollowsUntilTheExecutionEnds(t *testing.T) {
	// Arrange
	server := newLogsAPI(t, 1)

	// Act
	r := executeWithErrOut(t, newLogsCmd(build), "-e", "release-check", "--server", server, "-f", "-t", "merge.feature")

	// Assert
	require.NoError(t, r.err)
	assert.Equal(t, at(20)+"  merging\n"+at(30)+"  merged\n"+at(40)+"  [<none>]  passed    \"Merge train runs in order\"\n", r.out)
}

func TestLogsRefusesASelectionOfNothing(t *testing.T) {
	// Arrange
	server := newLogsAPI(t, 1000)

	// Act
	r := executeWithErrOut(t, newLogsCmd(build), "-e", "release-check", "--server", server, "-t", "nope.feature")

	// Assert
	require.ErrorContains(t, r.err, "no scenario of the execution matches -t and -l")
	assert.Equal(t, KindFailed, KindOf(r.err))
}

func TestGetWatchPrintsAgainOnEachChange(t *testing.T) {
	// Arrange
	var reads atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/event":
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, "id: 1\nevent: ExecutionChangedEvent\ndata: {}\n\n")
			w.(http.Flusher).Flush()
			<-r.Context().Done()
		case "/api/v1/execution":
			state := "RUNNING"
			if reads.Add(1) > 1 {
				state = "COMPLETE"
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `[{"id":"e1","name":"release-check","path":"/p","project":"cli","scenario":[],"maximumConcurrency":1,"tags":[],"reportDirectory":"/r","state":"`+state+`","creationDate":`+stamp(0)+`,"scenarioCount":{}}]`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	ctx, cancel := context.WithTimeout(t.Context(), 1500*time.Millisecond)
	defer cancel()
	c := newGetCmd(build)
	c.SilenceUsage = true
	var out bytes.Buffer
	c.SetOut(&out)
	c.SetErr(io.Discard)
	c.SetArgs([]string{"executions", "-p", "cli", "-w", "-o", "name", "--server", srv.URL})

	// Act
	err := c.ExecuteContext(ctx)

	// Assert
	// Ctrl+C, here the deadline, ends the watch.
	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Equal(t, "execution/release-check\n\nexecution/release-check\n", out.String())
	assert.Equal(t, int32(2), reads.Load())
}
