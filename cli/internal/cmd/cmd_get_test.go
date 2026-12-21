package cmd

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/cmd/client"
)

// A web API that answers the reads with two projects' executions, one execution's features and scenarios, a preset,
// a plugin and the configuration.
func fakeAPI(t *testing.T) string {
	t.Helper()
	answers := map[string]string{
		"/api/v1/project": `[
			{"name":"cli","kind":"git","path":"/h/projects/cli","tags":[],"numberOfFeatures":5,"uri":"https://git.example/cli.git","ref":"main","href":"/api/v1/project/cli","numberOfExecutions":2,"numberOfRunningExecutions":1},
			{"name":"sandbox","kind":"local","path":"/h/projects/sandbox","tags":[],"numberOfFeatures":3,"href":"/api/v1/project/sandbox","numberOfRunningExecutions":0}]`,
		"/api/v1/project/cli": `{"name":"cli","kind":"git","path":"/h/projects/cli","tags":["ci"],"numberOfFeatures":5,"uri":"https://git.example/cli.git","ref":"main","href":"/api/v1/project/cli"}`,
		"/api/v1/execution": `[
			{"id":"e1","name":"smoke","path":"/p","project":"cli","scenario":[],"maximumConcurrency":2,"tags":[],"reportDirectory":"/r","state":"COMPLETE","creationDate":"2026-12-15T10:00:00Z","startDate":"2026-12-15T10:00:00Z","completionDate":"2026-12-15T10:19:20Z","scenarioCount":{"PASSED":27,"FAILED":0}},
			{"id":"e2","name":"release","path":"/p","project":"cli","ref":"main","commit":"4f2a9c1d","scenario":[],"numberOfFeatures":2,"numberOfSelectedScenarios":3,"parameters":{"version":"0.1.0"},"maximumConcurrency":2,"tags":[],"reportDirectory":"/r","state":"RUNNING","creationDate":"2026-12-21T11:46:00Z","startDate":"2026-12-21T11:46:00Z","scenarioCount":{"PASSED":1,"FAILED":1,"RUNNING":1}},
			{"id":"e3","name":"smoke","path":"/p","project":"sandbox","scenario":[],"maximumConcurrency":1,"tags":[],"reportDirectory":"/r","state":"STOPPED","creationDate":"2026-12-20T12:00:00Z","scenarioCount":{}}]`,
		"/api/v1/execution/e2/feature": `[
			{"id":"f1","name":"Merge request pipelines","path":"mr.feature","state":"RUNNING","startDate":"2026-12-21T11:46:00Z","scenarioCount":{"PASSED":1,"RUNNING":1}},
			{"id":"f2","name":"Approvals","path":"sub/approvals.feature","state":"FAILED","startDate":"2026-12-21T11:46:00Z","completionDate":"2026-12-21T11:47:00Z","scenarioCount":{"FAILED":1}}]`,
		"/api/v1/execution/e2/scenario": `[
			{"id":"s1","featureId":"f1","name":"Push starts a pipeline","tag":["@gitlab"],"line":3,"executionGroup":"gitlab","state":"PASSED","startDate":"2026-12-21T11:46:00Z","completionDate":"2026-12-21T11:47:12Z","stepCount":3,"finishedStepCount":3},
			{"id":"s2","featureId":"f1","name":"New push cancels the old pipeline","line":9,"executionGroup":"gitlab","state":"RUNNING","startDate":"2026-12-21T11:47:12Z","stepCount":5,"finishedStepCount":3,"currentStep":{"index":3,"keyword":"And","text":"a second commit is pushed"}},
			{"id":"s3","featureId":"f2","name":"Deploy waits for approval","line":4,"state":"FAILED","startDate":"2026-12-21T11:46:00Z","completionDate":"2026-12-21T11:47:00Z","stepCount":2,"finishedStepCount":2}]`,
		"/api/v1/execution/e2/scenario/s3": `{"id":"s3","featureId":"f2","name":"Deploy waits for approval","line":4,"state":"FAILED","stepCount":2,"finishedStepCount":2,"href":"/x",
			"step":[{"index":0,"keyword":"Given","text":"the project","state":"PASSED","duration":1000},{"index":1,"keyword":"Then","text":"it waits","state":"FAILED","duration":2000,"error":"no approval"}]}`,
		"/api/v1/project/cli/preset":                  `[{"name":"staging","file":"presets/staging.preset.yaml","tag":"@sauron_preset_staging","numberOfScenarios":2,"parameters":[{"name":"env","value":"staging","resolvedValue":"staging"}],"href":"/x"}]`,
		"/api/v1/project/cli/preset/staging/scenario": `[{"path":"mr.feature","name":"Push starts a pipeline","line":3}]`,
		"/api/v1/plugin":                              `[{"id":"slack","name":"Slack","version":"1.2.0","kind":"grpc","setting":[{"key":"token","sensitive":true},{"key":"retries","value":3}]}]`,
		"/api/v1/vocabulary": `{"apiVersion":"sauron.raitonbl.github.io/v1","kind":"Vocabulary","spec":{"sentences":[
			{"keyword":"Given","text":"a project","source":"core"},{"keyword":"When","text":"a message is sent","source":"slack"},
			{"keyword":"Then","text":"the channel has it","source":"slack"}]}}`,
		"/api/v1/info": `{"version":"2.0.0","home":"/h","repository":{"kind":"gitlab"},"engine":{"name":"gitlab-ci","kind":"gitlab"},` +
			`"maximumConcurrency":4,"startDate":"2026-12-18T07:00:00Z"}`,
		"/api/v1/configuration": `[{"key":"repository.kind","value":"gitlab"},{"key":"repository.token","sensitive":true}]`,
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := answers[r.URL.Path]
		w.Header().Set("Content-Type", "application/json")
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"code":"NOT_FOUND","reason":"not found"}`))
			return
		}
		if r.URL.Path == "/api/v1/execution" && r.URL.Query().Get("project") == "sandbox" {
			body = `[{"id":"e3","name":"smoke","path":"/p","project":"sandbox","scenario":[],"maximumConcurrency":1,"tags":[],"reportDirectory":"/r","state":"STOPPED","creationDate":"2026-12-20T12:00:00Z","scenarioCount":{}}]`
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func TestReadCommands(t *testing.T) {
	server := fakeAPI(t)
	tests := []struct {
		name     string
		cmd      func() *cobra.Command
		args     []string
		want     []string
		absent   []string
		wantMsg  string
		wantKind Kind
	}{
		{
			name: "projects",
			cmd:  func() *cobra.Command { return newGetCmd(build) }, args: []string{"projects"},
			want:   []string{"NAME      SOURCE   REF      FILES   EXECUTIONS   RUNNING   AGE\n", "cli       git      main     5       2            1         <none>\n", "sandbox   local    <none>"},
			absent: []string{"URI"},
		},
		{name: "projects wide shows the URI", cmd: func() *cobra.Command { return newGetCmd(build) }, args: []string{"proj", "-o", "wide"}, want: []string{"URI", "https://git.example/cli.git"}},
		{
			name: "executions newest first, with their project",
			cmd:  func() *cobra.Command { return newGetCmd(build) }, args: []string{"executions"},
			want: []string{"NAME      PROJECT   STATUS        PASSED   FAILED   DURATION   AGE\nrelease   cli       ▶ RUNNING     1        1", "\nsmoke     sandbox   ⊘ CANCELLED", "\nsmoke     cli       ✓ PASSED      27       0        19m20s"},
		},
		{name: "executions by status", cmd: func() *cobra.Command { return newGetCmd(build) }, args: []string{"ex", "-l", "status=passed", "-o", "name"}, want: []string{"execution/smoke\n"}, absent: []string{"release"}},
		{name: "executions as the API's yaml", cmd: func() *cobra.Command { return newGetCmd(build) }, args: []string{"ex", "-p", "sandbox", "-o", "yaml"}, want: []string{"- id: e3\n  name: smoke\n"}},
		{name: "features of an execution", cmd: func() *cobra.Command { return newGetCmd(build) }, args: []string{"ft", "-e", "release", "-t", "sub"}, want: []string{"sub/approvals.feature   ✗ FAILED   1"}, absent: []string{"mr.feature"}},
		{
			name: "scenarios in their group's order",
			cmd:  func() *cobra.Command { return newGetCmd(build) }, args: []string{"sc", "-e", "release"},
			want: []string{"Push starts a pipeline              gitlab   1        Merge request pipelines", "New push cancels the old pipeline   gitlab   2", "Deploy waits for approval           <none>   <none>   Approvals"},
		},
		{name: "scenarios by tag, @ or not", cmd: func() *cobra.Command { return newGetCmd(build) }, args: []string{"sc", "-e", "release", "-l", "tag=gitlab", "-o", "name"}, want: []string{"scenario/Push starts a pipeline\n"}, absent: []string{"New push"}},
		{name: "scenarios by test", cmd: func() *cobra.Command { return newGetCmd(build) }, args: []string{"sc", "-e", "release", "-t", "mr.feature:New push cancels the old pipeline", "-o", "name"}, want: []string{"scenario/New push cancels the old pipeline\n"}, absent: []string{"Push starts"}},
		{
			name: "groups: the queue, then the pool",
			cmd:  func() *cobra.Command { return newGetCmd(build) }, args: []string{"grp", "-e", "release"},
			want: []string{"gitlab   queue   ▶ RUNNING   1/2    New push cancels the old pipeline   <none>", "<none>   pool    ✗ FAILED    1/1"},
		},
		{name: "presets of a project", cmd: func() *cobra.Command { return newGetCmd(build) }, args: []string{"ps", "-p", "cli"}, want: []string{"staging   @sauron_preset_staging   2           1"}},
		{name: "plugins, with the sentences each declares", cmd: func() *cobra.Command { return newGetCmd(build) }, args: []string{"pl"}, want: []string{"NAME    KIND   VERSION   SENTENCES\nslack   grpc   1.2.0     2\n"}},
		{name: "two projects hold the name", cmd: func() *cobra.Command { return newGetCmd(build) }, args: []string{"sc", "-e", "smoke"}, wantMsg: `execution "smoke" is in more than one project: cli/smoke, sandbox/smoke; name one with -p`, wantKind: KindFailed},
		{name: "no execution of that name", cmd: func() *cobra.Command { return newGetCmd(build) }, args: []string{"sc", "-e", "nope"}, wantMsg: `execution "nope" not found`, wantKind: KindFailed},
		{name: "a selector key it does not filter on", cmd: func() *cobra.Command { return newGetCmd(build) }, args: []string{"ex", "-l", "group=x"}, wantMsg: "the keys are status", wantKind: KindUsage},
		{name: "a format the command does not print", cmd: func() *cobra.Command { return newGetCmd(build) }, args: []string{"grp", "-e", "release", "-o", "json"}, wantMsg: "-o json: this command prints table, wide, name", wantKind: KindUsage},
		{name: "-e is required", cmd: func() *cobra.Command { return newGetCmd(build) }, args: []string{"sc"}, wantMsg: `required flag(s) "execution" not set`, wantKind: KindUsage},
		{name: "-q prints nothing", cmd: func() *cobra.Command { return newGetCmd(build) }, args: []string{"proj", "-q"}, absent: []string{"cli"}},
		{
			name: "describe a project, with the list's counts",
			cmd:  func() *cobra.Command { return newDescribeCmd(build) }, args: []string{"project", "cli"},
			want: []string{"Name:         cli\n", "Source:       git https://git.example/cli.git (main)\n", "Executions:   2, 1 running\n", "Presets:      staging\n"},
		},
		{name: "describe a project that does not exist", cmd: func() *cobra.Command { return newDescribeCmd(build) }, args: []string{"project", "nope"}, wantMsg: "not found", wantKind: KindFailed},
		{
			name: "describe an execution",
			cmd:  func() *cobra.Command { return newDescribeCmd(build) }, args: []string{"ex", "release"},
			want: []string{"Status:       ▶ RUNNING\n", "Source:       /p (main at 4f2a9c1)\n", "Scope:        2 files, 3 scenarios\n", "Scenarios:    1 failed, 1 passed, 1 running\n", "Parameters:   version=0.1.0\n", "Groups:\nNAME     MODE    STATUS"},
		},
		{
			name: "describe a scenario, with its steps",
			cmd:  func() *cobra.Command { return newDescribeCmd(build) }, args: []string{"sc", "Deploy waits for approval", "-e", "release"},
			want: []string{"Feature:   Approvals\n", "File:      sub/approvals.feature:4\n", "Steps:\nSTATUS     STEP                DURATION   ERROR\n✓ PASSED   Given the project   1s         <none>\n✗ FAILED   Then it waits       2s         no approval\n"},
		},
		{name: "describe a preset", cmd: func() *cobra.Command { return newDescribeCmd(build) }, args: []string{"ps", "staging", "-p", "cli"}, want: []string{"Tag:        @sauron_preset_staging\n", "env    staging   staging", "Reaches:\nNAME                     FILE\nPush starts a pipeline   mr.feature:3\n"}},
		{name: "describe a plugin hides a secret", cmd: func() *cobra.Command { return newDescribeCmd(build) }, args: []string{"pl", "slack"}, want: []string{"token     <sensitive>", "retries   3"}},
		{name: "describe a plugin as json", cmd: func() *cobra.Command { return newDescribeCmd(build) }, args: []string{"pl", "slack", "-o", "json"}, want: []string{"{\n  \"id\": \"slack\","}},
		{
			name: "status: the server, its setup and what runs",
			cmd:  func() *cobra.Command { return newStatusCmd(build) },
			want: []string{"Server:      http://127.0.0.1:", ", up ", "Repository:  gitlab\n", "Engine:      gitlab-ci (gitlab)\n", "Projects:    2\n", "Running:     1 execution, 1 scenario\n"},
		},
		{name: "config view of the server", cmd: func() *cobra.Command { return newConfigCmd(build) }, args: []string{"view"}, want: []string{"repository.kind    gitlab\nrepository.token   <sensitive>\n"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			t.Setenv("SAURON_HOME", t.TempDir())

			// Act
			out, err := executeCommand(t, tt.cmd(), append(tt.args, "--server", server)...)

			// Assert
			if tt.wantMsg != "" {
				assert.ErrorContains(t, err, tt.wantMsg)
				assert.Equal(t, tt.wantKind, KindOf(err))
				return
			}
			require.NoError(t, err)
			for _, w := range tt.want {
				assert.Contains(t, out, w)
			}
			for _, a := range tt.absent {
				assert.NotContains(t, out, a)
			}
		})
	}
}

func TestReadCommandsWithNoServer(t *testing.T) {
	t.Setenv("SAURON_HOME", t.TempDir())
	server := "http://127.0.0.1:" + strconv.Itoa(freePort(t))

	t.Run("a read is unreachable", func(t *testing.T) {
		// Act
		_, err := executeCommand(t, newGetCmd(build), "projects", "--server", server)

		// Assert
		assert.ErrorContains(t, err, "cannot reach Sauron at "+server)
		assert.Equal(t, KindUnreachable, KindOf(err))
	})
	t.Run("config view reads this machine's configuration", func(t *testing.T) {
		// Act
		r := executeWithErrOut(t, newConfigCmd(build), "view", "--server", server)

		// Assert
		require.NoError(t, r.err)
		assert.Contains(t, r.errOut, "No Sauron answers at "+server)
		assert.Contains(t, r.out, "execution.scenario_timeout                 30m0s\n")
	})
}

func TestSelector(t *testing.T) {
	tests := []struct {
		name    string
		text    string
		key     string
		values  []string
		want    bool
		wantErr string
	}{
		{name: "none matches every row", text: "", key: "status", values: []string{"FAILED"}, want: true},
		{name: "a key it does not select", text: "group=a", key: "status", values: []string{"FAILED"}, want: true},
		{name: "letter case aside", text: "status=failed", key: "status", values: []string{"FAILED"}, want: true},
		{name: "another value", text: "status=failed,group=a", key: "group", values: []string{"b"}, want: false},
		{name: "no value", text: "status=", wantErr: "each entry is key=value"},
		{name: "an unknown key", text: "colour=red", wantErr: "the keys are status, group"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			s, err := parseSelector(tt.text, "status", "group")

			// Assert
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, s.matches(tt.key, tt.values...))
		})
	}
}

func TestTestFilter(t *testing.T) {
	tests := []struct {
		name     string
		entries  testFilter
		path     string
		scenario string
		want     bool
	}{
		{name: "none keeps every one", path: "a.feature", want: true},
		{name: "the file", entries: testFilter{"a.feature"}, path: "a.feature", scenario: "x", want: true},
		{name: "a folder holds it", entries: testFilter{"sub/"}, path: "sub/a.feature", want: true},
		{name: "a folder whose name starts the same", entries: testFilter{"sub"}, path: "subway/a.feature", want: false},
		{name: "the scenario named", entries: testFilter{"a.feature:x"}, path: "a.feature", scenario: "x", want: true},
		{name: "another scenario", entries: testFilter{"a.feature:x"}, path: "a.feature", scenario: "y", want: false},
		{name: "a feature row, with no scenario", entries: testFilter{"a.feature:x"}, path: "a.feature", want: true},
		{name: "one of two", entries: testFilter{"b.feature", "a.feature"}, path: "a.feature", want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.entries.matches(tt.path, tt.scenario))
		})
	}
}

func TestGroupsOf(t *testing.T) {
	// Arrange
	scenarios := []client.Item[client.Scenario]{
		{Value: client.Scenario{Name: "a", ExecutionGroup: "g", State: "PASSED"}},
		{Value: client.Scenario{Name: "pool", State: "PENDING"}},
		{Value: client.Scenario{Name: "b", ExecutionGroup: "g", State: "FAILED"}},
		{Value: client.Scenario{Name: "c", ExecutionGroup: "h", State: "PENDING"}},
		{Value: client.Scenario{Name: "d", ExecutionGroup: "h", State: "PENDING"}},
	}

	// Act
	got := groupsOf(scenarios)

	// Assert
	require.Len(t, got, 3)
	assert.Equal(t, []string{"g", "FAILED", "2/2", "", ""}, []string{got[0].name, got[0].state, strconv.Itoa(got[0].done) + "/" + strconv.Itoa(got[0].total), got[0].now, got[0].next})
	assert.Equal(t, []string{"h", "PENDING", "c"}, []string{got[1].name, got[1].state, got[1].next})
	assert.Equal(t, []string{"", "PENDING", ""}, []string{got[2].name, got[2].state, got[2].next}, "the pool has no order, so no next")
}

func TestVocabularyReads(t *testing.T) {
	cfg := writeConfig(t, specTwoEngines)
	tests := []struct {
		name     string
		args     []string
		want     []string
		absent   []string
		wantMsg  string
		wantKind Kind
	}{
		{name: "the sentences", args: []string{"sentences"}, want: []string{"NAME", "KIND", "SOURCE", "Given   core"}},
		{name: "the sentences of one kind", args: []string{"sen", "-l", "kind=then", "-o", "yaml"}, want: []string{"- keyword: Then\n"}, absent: []string{"keyword: Given"}},
		{name: "the sentences that mention a toolchain", args: []string{"sen", "--search", "TOOLCHAIN", "-o", "name"}, want: []string{"sentence/the go toolchain is staged as "}, absent: []string{"sentence/the npm package"}},
		{name: "the types", args: []string{"types", "--search", "calendar date"}, want: []string{"date   A calendar date"}},
		{name: "the whole document", args: []string{"voc", "-o", "yaml"}, want: []string{"kind: Vocabulary\n", "  sentences:\n"}},
		{name: "the document has no table", args: []string{"vocabulary"}, wantMsg: "vocabulary has no table form", wantKind: KindUsage},
		{name: "the document in json", args: []string{"voc", "-o", "json"}, want: []string{`"kind": "Vocabulary"`}},
		{name: "--engine selects an engine that is not Git", args: []string{"voc", "-o", "yaml", "--engine", "argo"}, want: []string{"engine: argo"}, absent: []string{"on the merge request"}},
		{name: "--repository-kind overrides the configuration", args: []string{"voc", "-o", "yaml", "--repository-kind", "github"}, want: []string{"repository: github"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			out, err := executeCommand(t, newGetCmd(build), append(tt.args, "--config", cfg)...)

			// Assert
			if tt.wantMsg != "" {
				assert.ErrorContains(t, err, tt.wantMsg)
				assert.Equal(t, tt.wantKind, KindOf(err))
				return
			}
			require.NoError(t, err)
			for _, w := range tt.want {
				assert.Contains(t, out, w)
			}
			for _, a := range tt.absent {
				assert.NotContains(t, out, a)
			}
		})
	}
}

func TestPluginsTableWithNoVocabulary(t *testing.T) {
	// Arrange
	items := []client.Item[client.Plugin]{{Value: client.Plugin{ID: "slack", Kind: "grpc", Version: "1.2.0"}}}
	var out strings.Builder

	// Act
	err := pluginsTable(items, nil).Write(&out, false)

	// Assert
	require.NoError(t, err)
	assert.Equal(t, "NAME    KIND   VERSION   SENTENCES\nslack   grpc   1.2.0     <none>\n", out.String())
}
