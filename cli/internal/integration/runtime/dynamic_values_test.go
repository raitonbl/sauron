package runtime

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/plugin-sdk/step"
)

func TestResolver(t *testing.T) {
	rc := RunContext{
		Parameters:    map[string]string{"version": "1.2.3"},
		Configuration: map[string]any{"execution": map[string]any{"scenario_timeout": "30m0s"}},
		Repository:    Repository{Kind: "gitlab", URL: "https://gitlab.local"},
		Engine:        Engine{Name: "gitlab-ci", Kind: "gitlab"},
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
