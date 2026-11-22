package notation

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// resolver fills {{ .k }} with values[k], and fails a template it does not know.
func resolver(values map[string]string) Resolver {
	return func(_ context.Context, text string) (string, error) {
		for k, v := range values {
			text = strings.ReplaceAll(text, "{{ ."+k+" }}", v)
		}
		if strings.Contains(text, "{{") {
			return "", errors.New("no value")
		}
		return text, nil
	}
}

func TestDeclarationValues(t *testing.T) {
	values := map[string]string{"job": "build", "limit": "5m", "branch": "main", "sha": "abc"}
	tests := []struct {
		name        string
		declaration string
		captures    []string
		block       any
		resolve     Resolver
		want        []any
		wantErr     string
	}{
		{
			name:        "converts each capture",
			declaration: "job {string} should take at most {duration}",
			captures:    []string{"build", "5m"},
			want:        []any{"build", 5 * time.Minute},
		},
		{
			name:        "a nil resolve leaves dynamic values as written",
			declaration: "job {string}",
			captures:    []string{"{{ .job }}"},
			want:        []any{"{{ .job }}"},
		},
		{
			name:        "fills each capture first",
			declaration: "job {string} should take at most {duration}",
			captures:    []string{"{{ .job }}", "{{ .limit }}"},
			resolve:     resolver(values),
			want:        []any{"build", 5 * time.Minute},
		},
		{
			name:        "fills each table cell",
			declaration: "started with the variables {table}",
			block:       Table{Header: []string{"name", "value"}, Rows: [][]string{{"ref", "{{ .branch }}"}}},
			resolve:     resolver(values),
			want:        []any{Table{Header: []string{"name", "value"}, Rows: [][]string{{"ref", "main"}}}},
		},
		{
			name:        "fills the doc string",
			declaration: "the file {string} is staged with {docstring}",
			captures:    []string{"VERSION"},
			block:       DocString{Content: "{{ .sha }}", MediaType: "text"},
			resolve:     resolver(values),
			want:        []any{"VERSION", DocString{Content: "abc", MediaType: "text"}},
		},
		{
			name:        "a capture it cannot fill",
			declaration: "job {string}",
			captures:    []string{"{{ .missing }}"},
			resolve:     resolver(values),
			wantErr:     "no value",
		},
		{
			name:        "a table cell it cannot fill",
			declaration: "started with the variables {table}",
			block:       Table{Header: []string{"name"}, Rows: [][]string{{"{{ .missing }}"}}},
			resolve:     resolver(values),
			wantErr:     "{table} row 2: no value",
		},
		{
			name:        "a doc string it cannot fill",
			declaration: "staged with {docstring}",
			block:       DocString{Content: "{{ .missing }}"},
			resolve:     resolver(values),
			wantErr:     "{docstring}: no value",
		},
		{
			name:        "a capture that does not convert",
			declaration: "log should match {regexp}",
			captures:    []string{"(unclosed"},
			wantErr:     `{regexp} "(unclosed"`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			d := MustParse(tt.declaration)

			// Act
			got, err := d.Values(t.Context(), tt.captures, tt.block, tt.resolve)

			// Assert
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
