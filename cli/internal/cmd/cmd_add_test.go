package cmd

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A web API for the actions: a git project "cli" with a finished and a running execution, a local project "sandbox"
// with none, and the requests it received, "METHOD path body".
type actionAPI struct {
	url      string
	mu       sync.Mutex
	received []string
}

func newActionAPI(t *testing.T) *actionAPI {
	t.Helper()
	a := &actionAPI{}
	executions := `[
		{"id":"e1","name":"smoke","path":"/p","project":"cli","scenario":[],"maximumConcurrency":1,"tags":[],"reportDirectory":"/r","state":"COMPLETE","creationDate":"2026-12-21T10:00:00Z","scenarioCount":{}},
		{"id":"e2","name":"release","path":"/p","project":"cli","scenario":[],"maximumConcurrency":1,"tags":[],"reportDirectory":"/r","state":"RUNNING","creationDate":"2026-12-21T11:00:00Z","scenarioCount":{}}]`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		a.mu.Lock()
		a.received = append(a.received, strings.TrimSpace(r.Method+" "+r.URL.Path+" "+string(body)))
		a.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch r.Method + " " + r.URL.Path {
		case "GET /api/v1/project/cli":
			_, _ = io.WriteString(w, `{"name":"cli","kind":"git","path":"/h/projects/cli","tags":[],"numberOfFeatures":1,"href":"/x"}`)
		case "GET /api/v1/project/sandbox":
			_, _ = io.WriteString(w, `{"name":"sandbox","kind":"local","path":"/h/projects/sandbox","tags":[],"numberOfFeatures":1,"href":"/x"}`)
		case "GET /api/v1/execution":
			if r.URL.Query().Get("project") == "sandbox" {
				_, _ = io.WriteString(w, `[]`)
				return
			}
			_, _ = io.WriteString(w, executions)
		case "POST /api/v1/project":
			w.WriteHeader(http.StatusCreated)
			_, _ = io.WriteString(w, `{"name":"new","kind":"git","path":"/h/projects/new","tags":[],"numberOfFeatures":2,"href":"/x"}`)
		case "POST /api/v1/validation":
			if strings.Contains(string(body), `"bad"`) {
				_, _ = io.WriteString(w, `{"state":"INVALID","feature":[{"path":"a.feature","numberOfScenarios":1,"selected":true,"problem":[{"type":"SYNTAX","line":2,"reason":"no"}]}]}`)
				return
			}
			_, _ = io.WriteString(w, `{"state":"OK","feature":[{"path":"a.feature","numberOfScenarios":3,"selected":true},{"path":"index.yaml","numberOfScenarios":0,"selected":true}]}`)
		case "DELETE /api/v1/project/sandbox", "DELETE /api/v1/execution/e1":
			w.WriteHeader(http.StatusNoContent)
		case "PATCH /api/v1/execution/e2":
			_, _ = io.WriteString(w, strings.Replace(executions[strings.Index(executions, `{"id":"e2"`):len(executions)-1], `"RUNNING"`, `"CANCELLING"`, 1))
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"code":"NOT_FOUND","reason":"not found"}`)
		}
	}))
	t.Cleanup(srv.Close)
	a.url = srv.URL
	return a
}

// The requests that changed something: every one but a GET.
func (a *actionAPI) changes() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	var out []string
	for _, r := range a.received {
		if !strings.HasPrefix(r, "GET ") {
			out = append(out, r)
		}
	}
	return out
}

func TestActionCommands(t *testing.T) {
	tests := []struct {
		name        string
		cmd         func() *cobra.Command
		args        []string
		in          string
		want        []string
		wantChanges []string
		wantMsg     string
		wantKind    Kind
	}{
		{
			name: "add a project, then check it",
			cmd:  func() *cobra.Command { return newAddCmd(build) }, args: []string{"project", "new", "https://git.example/new.git", "--ref", "v1", "--path", "ci"},
			want:        []string{"Cloning https://git.example/new.git at v1...\n", "project/new added\n", "Checked 1 files: OK, 3 scenarios\n"},
			wantChanges: []string{`POST /api/v1/project {"name":"new","uri":"https://git.example/new.git","ref":"v1","subPath":"ci"}`, `POST /api/v1/validation {"project":"new"}`},
		},
		{
			name: "remove a local project, typing its name",
			cmd:  func() *cobra.Command { return newRemoveCmd(build) }, args: []string{"project", "sandbox"}, in: "sandbox\n",
			want:        []string{"This removes sandbox and its 0 executions from Sauron, and deletes its folder /h/projects/sandbox.\nType the project name to confirm: ", "project/sandbox removed\n"},
			wantChanges: []string{"DELETE /api/v1/project/sandbox"},
		},
		{name: "another name removes nothing", cmd: func() *cobra.Command { return newRemoveCmd(build) }, args: []string{"project", "sandbox"}, in: "sandbo\n", wantMsg: "not confirmed: nothing was changed", wantKind: KindFailed},
		{
			name: "a project with a running execution is refused",
			cmd:  func() *cobra.Command { return newRemoveCmd(build) }, args: []string{"project", "cli", "-y"},
			wantMsg: "cli has 1 running execution(s) (release).\nStop it first: sauron stop execution release -p cli", wantKind: KindFailed,
		},
		{name: "remove a finished execution with -y", cmd: func() *cobra.Command { return newRemoveCmd(build) }, args: []string{"ex", "smoke", "-y"}, want: []string{"execution/smoke removed\n"}, wantChanges: []string{"DELETE /api/v1/execution/e1"}},
		{name: "a running execution is not removed", cmd: func() *cobra.Command { return newRemoveCmd(build) }, args: []string{"ex", "release", "-y"}, wantMsg: "execution release is RUNNING.\nStop it first", wantKind: KindFailed},
		{name: "stop a running execution", cmd: func() *cobra.Command { return newStopCmd(build) }, args: []string{"execution", "release", "-y"}, want: []string{"execution/release stopping\n"}, wantChanges: []string{`PATCH /api/v1/execution/e2 {"state":"CANCELLING"}`}},
		{name: "an execution that ended is not stopped", cmd: func() *cobra.Command { return newStopCmd(build) }, args: []string{"ex", "smoke", "-y"}, wantMsg: "execution smoke already ended: PASSED", wantKind: KindFailed},
		{name: "check a project of the server", cmd: func() *cobra.Command { return newCheckCmd(build, newOptions(nil)) }, args: []string{"-p", "cli", "-t", "a.feature"}, want: []string{"OK\n"}, wantChanges: []string{`POST /api/v1/validation {"project":"cli","scenario":["a.feature"]}`}},
		{name: "an invalid project exits 1", cmd: func() *cobra.Command { return newCheckCmd(build, newOptions(nil)) }, args: []string{"-p", "bad"}, wantMsg: "one or more feature files are invalid", wantKind: KindFailed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			t.Setenv("SAURON_HOME", t.TempDir())
			api := newActionAPI(t)
			c := tt.cmd()
			c.SetIn(strings.NewReader(tt.in))

			// Act
			r := executeWithErrOut(t, c, append(tt.args, "--server", api.url)...)

			// Assert
			if tt.wantMsg != "" {
				assert.ErrorContains(t, r.err, tt.wantMsg)
				assert.Equal(t, tt.wantKind, KindOf(r.err))
				return
			}
			require.NoError(t, r.err)
			for _, w := range tt.want {
				assert.Contains(t, r.out+r.errOut, w)
			}
			assert.Equal(t, tt.wantChanges, api.changes())
		})
	}
}

func TestCanAsk(t *testing.T) {
	t.Run("-y asks nothing", func(t *testing.T) {
		assert.NoError(t, canAsk(&cobra.Command{}, true))
	})
	t.Run("a reader the caller set can answer", func(t *testing.T) {
		c := &cobra.Command{}
		c.SetIn(strings.NewReader("x"))
		assert.NoError(t, canAsk(c, false))
	})
	t.Run("the null device cannot", func(t *testing.T) {
		// Arrange
		f, err := os.Open(os.DevNull)
		require.NoError(t, err)
		t.Cleanup(func() { _ = f.Close() })
		c := &cobra.Command{Use: "stop"}
		c.SetIn(f)

		// Act
		err = canAsk(c, false)

		// Assert
		assert.ErrorContains(t, err, "input is not a terminal")
	})
	t.Run("a file that is no terminal cannot", func(t *testing.T) {
		// Arrange
		f, err := os.CreateTemp(t.TempDir(), "in")
		require.NoError(t, err)
		t.Cleanup(func() { _ = f.Close() })
		c := &cobra.Command{Use: "remove"}
		c.SetIn(f)

		// Act
		err = canAsk(c, false)

		// Assert
		assert.ErrorContains(t, err, "remove asks before it acts, and the input is not a terminal: give -y")
		assert.Equal(t, KindUsage, KindOf(err))
	})
}
