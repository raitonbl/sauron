package runtime

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/plugin-sdk/step"

	"github.com/raitonbl/sauron/cli/internal/app/config"
)

func TestResolver(t *testing.T) {
	rc := RunContext{
		Parameters:    map[string]string{"version": "1.2.3"},
		Configuration: map[string]any{"execution": map[string]any{"scenario_timeout": "30m0s"}},
		Repository:    Repository{Kind: "gitlab", URL: "https://gitlab.local"},
		Engine:        Engine{Name: "gitlab-ci", Kind: "gitlab"},
		Date:          time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC),
		HTTPServers:   map[string]string{"nexus": "https://nexus.local"},
	}
	tests := []struct {
		name    string
		text    string
		want    string
		wantMsg string
	}{
		{name: "no dynamic value", text: "plain {text}", want: "plain {text}"},
		{name: "a parameter", text: "v{{ .Parameters.version }}", want: "v1.2.3"},
		{name: "the configuration and its alias", text: "{{ .Configuration.execution.scenario_timeout }}/{{ .Config.execution.scenario_timeout }}", want: "30m0s/30m0s"},
		{name: "the repository", text: "{{ .Repository.Kind }} {{ .Repository.URL }}", want: "gitlab https://gitlab.local"},
		{name: "the engine", text: "{{ .Engine.Name }}", want: "gitlab-ci"},
		{name: "the commit", text: "{{ .Git.Commit.ShortSHA | upper }}", want: "0123ABCD"},
		{name: "the Git event and branch", text: "{{ .Git.Event }} on {{ .Git.Branch }}", want: "merge_request on release/1"},
		{name: "the merge request", text: "!{{ .MergeRequest.ID }} {{ .MergeRequest.URL }}", want: "!4 https://gitlab.local/mr/4"},
		{name: "the workflow", text: "{{ .Workflow.ID }}", want: "42"},
		{name: "a workflow its engine does not number", text: "{{ .Workflow.IID }}", wantMsg: `.Workflow.IID: map has no entry for key "IID"`},
		{name: "the date", text: "{{ .Date.Year }}-{{ .Date.Month }}-{{ .Date.Day }}", want: "2026-12-08"},
		{name: "the instant", text: "{{ .Date.Instant }}", want: "1796720400000"},
		{name: "a date field in another case", text: "{{ .Date.day }}", wantMsg: `.Date.day: map has no entry for key "day"`},
		{name: "a server's URL", text: "{{ .HTTP.Servers.nexus.URL }}/repo", want: "https://nexus.local/repo"},
		{name: "an unknown server", text: "{{ .HTTP.Servers.npm.URL }}", wantMsg: `.HTTP.Servers.npm.URL: map has no entry for key "npm"`},
		{name: "a server's security", text: "{{ .HTTP.Servers.nexus.Security }}", wantMsg: `.HTTP.Servers.nexus.Security: map has no entry for key "Security"`},
		{name: "a value and its long form", text: "{{ .Values.limit }} {{ .Execution.Values.limit }}", want: "5m0s 5m0s"},
		{name: "trunc", text: "{{ .Git.Commit.SHA | trunc 4 }}", want: "0123"},
		{name: "lower", text: "{{ \"ABC\" | lower }}", want: "abc"},
		{name: "replace", text: "{{ .Git.Branch | replace \"/\" \"-\" }}", want: "release-1"},
		{name: "trimPrefix", text: "{{ .Git.Branch | trimPrefix \"release/\" }}", want: "1"},
		{name: "trimSuffix", text: "{{ .Parameters.version | trimSuffix \".3\" }}", want: "1.2"},
		{name: "regexQuote", text: "{{ .Parameters.version | regexQuote }}", want: `1\.2\.3`},
		{name: "printf", text: "{{ printf \"%05d\" .MergeRequest.ID }}", want: "00004"},
		{name: "literal braces", text: `{{"{{"}} .Values.x }}`, want: "{{ .Values.x }}"},
		{name: "a missing value names its key", text: "{{ .Values.digest }}", wantMsg: `.Values.digest: map has no entry for key "digest"`},
		{name: "a missing parameter", text: "{{ .Parameters.env }}", wantMsg: `.Parameters.env: map has no entry for key "env"`},
		{name: "if", text: "{{ if .Values.limit }}x{{ end }}", wantMsg: "if is not allowed"},
		{name: "range", text: "{{ range .Values }}x{{ end }}", wantMsg: "range is not allowed"},
		{name: "with", text: "{{ with .Values }}x{{ end }}", wantMsg: "with is not allowed"},
		{name: "define", text: `{{ define "x" }}y{{ end }}`, wantMsg: "define is not allowed"},
		{name: "template", text: `{{ template "x" }}`, wantMsg: "template is not allowed"},
		{name: "a variable", text: "{{ $x := 1 }}", wantMsg: "variables are not allowed"},
		{name: "default is not a function", text: `{{ .Values.x | default "y" }}`, wantMsg: `function "default" not defined`},
		{name: "a Go function not in the set", text: "{{ len .Values }}", wantMsg: `function "len" is not allowed`},
		{name: "a template that does not parse", text: "{{ .Values.x", wantMsg: "dynamic value"},
		{name: "a chain on a field", text: "{{ (.Parameters).version }}", wantMsg: "a chain is not allowed: name the field directly"},
		{name: "a chain on a Go function", text: `{{ (index .Parameters "version").x }}`, wantMsg: "a chain is not allowed: name the field directly"},
		{name: "a chain on call", text: "{{ (call .Parameters).x }}", wantMsg: "a chain is not allowed: name the field directly"},
		{name: "the parameters with no name", text: "{{ .Parameters }}", wantMsg: "name a parameter: .Parameters.<name>"},
		{name: "the parameters with no name, piped", text: "{{ .Parameters | printf \"%v\" }}", wantMsg: "name a parameter: .Parameters.<name>"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			s := NewState()
			s.Open()
			require.NoError(t, s.SetGitRef(step.GitRef{
				Branch: "release/1", SHA: "0123abcd99", Event: step.EventMergeRequest, At: time.Now(),
				MergeRequest: step.MergeRequest{ID: 4, URL: "https://gitlab.local/mr/4"},
			}))
			require.NoError(t, s.SetWorkflow(step.Workflow{ID: "42"}))
			require.NoError(t, s.Set("limit", 5*time.Minute))
			s.Seal()

			// Act
			got, err := NewResolver(s, rc)(t.Context(), tt.text)

			// Assert
			if tt.wantMsg != "" {
				assert.ErrorIs(t, err, errTemplate)
				assert.ErrorContains(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestResolverBeforeAnAction(t *testing.T) {
	// Arrange
	resolve := NewResolver(NewState(), RunContext{})

	// Act
	_, err := resolve(t.Context(), "{{ .Workflow.ID }}")

	// Assert
	assert.ErrorContains(t, err, `.Workflow.ID: map has no entry for key "Workflow"`)
}

func TestPresetResolver(t *testing.T) {
	cfg := config.Configuration{
		Repository: config.Repository{Kind: config.KindGitLab, URL: "https://gitlab.local", Token: "s3cr3t"},
		HTTP: config.HTTP{Servers: map[string]config.Server{
			"nexus": {URL: "https://nexus.local", Security: config.Security{Type: config.SecurityBearer, Token: "s3cr3t"}},
		}},
		Parameters: map[string]string{"version": "1.2.3"},
		// The execution's date, pinned in another zone just before midnight UTC.
		Date: time.Date(2027, 1, 1, 0, 59, 59, 0, time.FixedZone("CET", 3600)),
	}
	const knownOnlyToARun = "is known only to a run: a preset names only .Configuration, .HTTP.Servers and .Date"
	tests := []struct {
		name    string
		text    string
		want    string
		wantMsg string
	}{
		{name: "plain text", text: "staging", want: "staging"},
		{name: "a server's URL", text: "{{ .HTTP.Servers.nexus.URL }}/repo", want: "https://nexus.local/repo"},
		{name: "the configuration and its alias", text: "{{ .Configuration.repository.kind }} {{ .Config.repository.url }}", want: "gitlab https://gitlab.local"},
		{name: "the execution's pinned date, in UTC", text: "{{ .Date.Year }}-{{ .Date.Month }}-{{ .Date.Day }}", want: "2026-12-31"},
		{name: "the execution's pinned instant", text: "{{ .Date.Instant }}", want: "1798761599000"},
		{name: "a server's security", text: "{{ .HTTP.Servers.nexus.Security }}", wantMsg: `.HTTP.Servers.nexus.Security: map has no entry for key "Security"`},
		{name: "a parameter", text: "{{ .Parameters.version }}", wantMsg: ".Parameters.version " + knownOnlyToARun},
		{name: "the branch", text: "{{ .Git.Branch }}", wantMsg: ".Git.Branch " + knownOnlyToARun},
		{name: "the merge request", text: "{{ .MergeRequest.ID }}", wantMsg: ".MergeRequest.ID " + knownOnlyToARun},
		{name: "the workflow", text: "{{ .Workflow.ID }}", wantMsg: ".Workflow.ID " + knownOnlyToARun},
		{name: "a shared value", text: "{{ .Values.limit }}", wantMsg: ".Values.limit " + knownOnlyToARun},
		{name: "a shared value's long form", text: "{{ .Execution.Values.limit }}", wantMsg: ".Execution.Values.limit " + knownOnlyToARun},
		{name: "a file", text: "{{ .Files.report }}", wantMsg: ".Files.report " + knownOnlyToARun},
		{name: "the engine", text: "{{ .Engine.Name }}", wantMsg: ".Engine.Name " + knownOnlyToARun},
		{name: "a run-time field as a function's argument", text: `{{ printf "%s" .Git.Branch }}`, wantMsg: ".Git.Branch " + knownOnlyToARun},
		{name: "the whole data", text: `{{ printf "%v" . }}`, wantMsg: ". " + knownOnlyToARun},
		{name: "logic", text: "{{ if .Date.Year }}x{{ end }}", wantMsg: "if is not allowed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			resolve := NewPresetResolver(cfg)

			// Act
			got, err := resolve(t.Context(), tt.text)

			// Assert
			if tt.wantMsg != "" {
				require.ErrorContains(t, err, tt.wantMsg)
				assert.NotContains(t, err.Error(), "s3cr3t")
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestParameterNames(t *testing.T) {
	tests := []struct {
		name    string
		text    string
		want    []string
		wantErr error
	}{
		{name: "plain text", text: "a pipeline runs"},
		{name: "a parameter", text: "version {{ .Parameters.version }}", want: []string{"version"}},
		{name: "a piped parameter", text: "{{ .Parameters.env | upper }}", want: []string{"env"}},
		{name: "a function's argument", text: `{{ printf "%s-%s" .Parameters.a .Values.b }}`, want: []string{"a"}},
		{name: "several, each once", text: "{{ .Parameters.b }}/{{ .Parameters.a }}/{{ .Parameters.b }}", want: []string{"b", "a"}},
		{name: "no parameter", text: "{{ .Git.Branch }} {{ .Values.x }}"},
		{name: "a template that does not parse", text: "{{ .Parameters.x", wantErr: errTemplate},
		{name: "a template the resolver refuses", text: "{{ if .Parameters.x }}y{{ end }}", wantErr: errTemplate},
		{name: "a chain that hides a parameter", text: "{{ (.Parameters).x }}", wantErr: errTemplate},
		{name: "the parameters with no name", text: "{{ printf \"%v\" .Parameters }}", wantErr: errTemplate},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			text := tt.text

			// Act
			got, err := ParameterNames(text)

			// Assert
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
