package dynamic

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/internal/integration/state"
	"github.com/delfimarime/hecate/cli/pkg/plugin"
)

func TestResolver(t *testing.T) {
	rc := state.RunContext{
		Parameters:    map[string]string{"version": "1.2.3"},
		Configuration: map[string]any{"execution": map[string]any{"concurrency": 2}},
		Repository:    state.Repository{Kind: "gitlab", URL: "https://gitlab.local"},
		Engine:        state.Engine{Name: "gitlab-ci", Kind: "gitlab"},
	}
	tests := []struct {
		name    string
		text    string
		want    string
		wantErr string
	}{
		{name: "no dynamic value", text: "plain {text}", want: "plain {text}"},
		{name: "a parameter", text: "v{{ .Parameters.version }}", want: "v1.2.3"},
		{name: "the configuration and its alias", text: "{{ .Configuration.execution.concurrency }}/{{ .Config.execution.concurrency }}", want: "2/2"},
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
		{name: "a missing value names its key", text: "{{ .Values.digest }}", wantErr: `.Values.digest: map has no entry for key "digest"`},
		{name: "a missing parameter", text: "{{ .Parameters.env }}", wantErr: `.Parameters.env: map has no entry for key "env"`},
		{name: "if", text: "{{ if .Values.limit }}x{{ end }}", wantErr: "if is not allowed"},
		{name: "range", text: "{{ range .Values }}x{{ end }}", wantErr: "range is not allowed"},
		{name: "with", text: "{{ with .Values }}x{{ end }}", wantErr: "with is not allowed"},
		{name: "define", text: `{{ define "x" }}y{{ end }}`, wantErr: "define is not allowed"},
		{name: "template", text: `{{ template "x" }}`, wantErr: "template is not allowed"},
		{name: "a variable", text: "{{ $x := 1 }}", wantErr: "variables are not allowed"},
		{name: "default is not a function", text: `{{ .Values.x | default "y" }}`, wantErr: `function "default" not defined`},
		{name: "a Go function not in the set", text: "{{ len .Values }}", wantErr: `function "len" is not allowed`},
		{name: "a template that does not parse", text: "{{ .Values.x", wantErr: "dynamic value"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			s := state.New()
			require.NoError(t, s.Open())
			require.NoError(t, s.WithGitRef(plugin.GitRef{
				Branch: "release/1", SHA: "0123abcd99", Event: plugin.EventMergeRequest, At: time.Now(),
				MergeRequest: plugin.MergeRequest{ID: 4, URL: "https://gitlab.local/mr/4"},
			}))
			require.NoError(t, s.WithWorkflow(plugin.Workflow{ID: "42"}))
			require.NoError(t, s.Set("limit", 5*time.Minute))
			s.Seal()

			// Act
			got, err := Resolver(s, rc)(t.Context(), tt.text)

			// Assert
			if tt.wantErr != "" {
				assert.ErrorIs(t, err, ErrTemplate)
				assert.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestResolverBeforeAnAction(t *testing.T) {
	// Arrange
	resolve := Resolver(state.New(), state.RunContext{})

	// Act
	_, err := resolve(t.Context(), "{{ .Workflow.ID }}")

	// Assert
	assert.ErrorContains(t, err, `.Workflow.ID: map has no entry for key "Workflow"`)
}
