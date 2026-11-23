package runtime

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/cucumber/godog"
	messages "github.com/cucumber/messages/go/v34"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/sauron/plugin-sdk/step"
)

type variable struct {
	Name, Value string
}

type phase string

var (
	errNoName    = errors.New("no name column")
	errNoPhase   = errors.New("unknown phase")
	errNoVersion = errors.New("no version")
)

func readVariables(t step.Table) ([]variable, error) {
	if len(t.Header) == 0 || t.Header[0] != "name" {
		return nil, errNoName
	}
	out := make([]variable, 0, len(t.Rows))
	for _, r := range t.Rows {
		out = append(out, variable{Name: r[0], Value: r[1]})
	}
	return out, nil
}

func parsePhase(s string) (phase, error) {
	if s != "DONE" {
		return "", fmt.Errorf("%w: %q", errNoPhase, s)
	}
	return phase(s), nil
}

func readVersion(d step.DocString) (string, error) {
	if d.Content == "" {
		return "", errNoVersion
	}
	return d.Content, nil
}

func godogTable(rows ...[]string) *godog.Table {
	t := &godog.Table{}
	for _, r := range rows {
		cells := make([]*messages.PickleTableCell, len(r))
		for i, c := range r {
			cells[i] = &messages.PickleTableCell{Value: c}
		}
		t.Rows = append(t.Rows, &messages.PickleTableRow{Cells: cells})
	}
	return t
}

func TestBinderDecodes(t *testing.T) {
	var got []any
	tests := []struct {
		name        string
		declaration string
		fn          any
		args        []any
		want        []any
		wantErr     error
		wantMessage string
	}{
		{
			name:        "a table into typed rows, once filled",
			declaration: "started with the variables {table}",
			fn: func(_ context.Context, vars []variable) error {
				got = []any{vars}
				return nil
			},
			args: []any{godogTable([]string{"name", "value"}, []string{"ref", "{{ .branch }}"})},
			want: []any{[]variable{{Name: "ref", Value: "main"}}},
		},
		{
			name:        "a status into its type",
			declaration: `job "{string}" status should be {status}`,
			fn: func(_ context.Context, job string, p phase) error {
				got = []any{job, p}
				return nil
			},
			args: []any{"build", "DONE"},
			want: []any{"build", phase("DONE")},
		},
		{
			name:        "a table to its own type is not decoded",
			declaration: "the jobs should be {table}",
			fn: func(_ context.Context, jobs step.Table) error {
				got = []any{jobs}
				return nil
			},
			args: []any{godogTable([]string{"key"}, []string{"x"})},
			want: []any{step.Table{Header: []string{"key"}, Rows: [][]string{{"x"}}}},
		},
		{
			name:        "an invalid table fails before the function",
			declaration: "started with the variables {table}",
			fn:          func(context.Context, []variable) error { panic("not called") },
			args:        []any{godogTable([]string{"key", "value"})},
			wantErr:     errNoName,
			wantMessage: "{table}: no name column",
		},
		{
			name:        "an invalid status fails before the function",
			declaration: `job "{string}" status should be {status}`,
			fn:          func(context.Context, string, phase) error { panic("not called") },
			args:        []any{"build", "LATER"},
			wantErr:     errNoPhase,
			wantMessage: `{status}: unknown phase: "LATER"`,
		},
		{
			name:        "an invalid doc string fails before the function",
			declaration: "the file is staged with {docstring}",
			fn:          func(context.Context, string) error { panic("not called") },
			args:        []any{&godog.DocString{}},
			wantErr:     errNoVersion,
			wantMessage: "{docstring}: no version",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			got = nil
			b := NewBinder(resolver(map[string]string{"branch": "main"}), WithDecoder(readVariables), WithDecoder(parsePhase), WithDecoder(readVersion))
			_, step, err := bind(t, b, tt.declaration, tt.fn)
			require.NoError(t, err)

			// Act
			out := callStep(step, append([]any{t.Context()}, tt.args...))

			// Assert
			if tt.wantErr != nil {
				err, _ := out[1].(error)
				require.ErrorIs(t, err, tt.wantErr)
				assert.ErrorContains(t, err, tt.wantMessage)
				return
			}
			assert.Nil(t, out[1])
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestMethodRefusesATypeWithoutADecoder(t *testing.T) {
	tests := []struct {
		name    string
		opts    []Option
		wantErr string
	}{
		{name: "without its decoder", wantErr: "its block cannot be a []runtime.variable"},
		{name: "with another decoder", opts: []Option{WithDecoder(parsePhase)}, wantErr: "its block cannot be a []runtime.variable"},
		{name: "with its decoder", opts: []Option{WithDecoder(readVariables)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			b := NewBinder(nil, tt.opts...)

			// Act
			_, _, err := bind(t, b, "started with the variables {table}", func(context.Context, []variable) error { return nil })

			// Assert
			if tt.wantErr == "" {
				assert.NoError(t, err)
				return
			}
			assert.ErrorContains(t, err, tt.wantErr)
		})
	}
}
