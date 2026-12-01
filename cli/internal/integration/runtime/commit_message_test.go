package runtime

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/app/config"
)

func TestCommitMessageRenders(t *testing.T) {
	tests := []struct {
		name     string
		template string
		wantMsg  string
	}{
		{name: "the default", template: "test(sauron): change made by sauron-cli execution {{ .Execution.Name }} ({{ .Execution.ID }})"},
		{name: "every field", template: "{{ .Collection }} {{ .Feature.Name }} {{ .Scenario.Name | upper | trunc 10 }}"},
		{name: "empty", template: " ", wantMsg: "repository.commit_message: is empty"},
		{
			name: "a parameter, which the history would keep", template: "{{ .Parameters.token }}",
			wantMsg: `repository.commit_message: runtime: dynamic value "{{ .Parameters.token }}": .Parameters.token: map has no entry for key "Parameters"`,
		},
		{
			name: "a field of no shape", template: "{{ .Execution.Branch }}",
			wantMsg: `repository.commit_message: runtime: dynamic value "{{ .Execution.Branch }}": .Execution.Branch: map has no entry for key "Branch"`,
		},
		{
			name: "logic", template: "{{ if .Collection }}x{{ end }}",
			wantMsg: `repository.commit_message: runtime: dynamic value "{{ if .Collection }}x{{ end }}": if is not allowed: a dynamic value has no logic`,
		},
		{
			name: "a template that does not parse", template: "{{ .Collection",
			wantMsg: `repository.commit_message: runtime: dynamic value "{{ .Collection": template: dynamic value:1: unclosed action`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			err := CommitMessageRenders(config.Configuration{Repository: config.Repository{CommitMessage: tt.template}})

			// Assert
			if tt.wantMsg != "" {
				assert.EqualError(t, err, tt.wantMsg)
				return
			}
			assert.NoError(t, err)
		})
	}
}

func TestCommitMessage(t *testing.T) {
	tests := []struct {
		name     string
		template string
		data     CommitMessageData
		want     string
	}{
		{
			name:     "the default",
			template: "test(sauron): change made by sauron-cli execution {{ .Execution.Name }} ({{ .Execution.ID }})",
			data:     CommitMessageData{ExecutionName: "nightly", ExecutionID: "01JDZ8AAAAAAAAAAAAAAAAAAAA"},
			want:     "test(sauron): change made by sauron-cli execution nightly (01JDZ8AAAAAAAAAAAAAAAAAAAA)",
		},
		{
			name:     "a control character in any field is a space",
			template: "{{ .Execution.Name }}|{{ .Execution.ID }}|{{ .Collection }}|{{ .Feature.Name }}|{{ .Scenario.Name }}",
			data: CommitMessageData{
				ExecutionName: "a\n\nSigned-off-by: x", ExecutionID: "b\r", Collection: "c\td", Feature: "e\x00", Scenario: "f\u0085g",
			},
			want: "a  Signed-off-by: x|b |c d|e |f g",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got, err := CommitMessage(tt.template, tt.data)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
