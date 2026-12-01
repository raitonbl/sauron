package runtime

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/cucumber/godog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/plugin-sdk/step"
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

func TestBinderDecodes(t *testing.T) {
	var got []any
	tests := []struct {
		name        string
		declaration string
		fn          any
		args        []any
		want        []any
		wantErr     error
		wantMsg     string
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
			wantMsg:     "{table}: no name column",
		},
		{
			name:        "an invalid status fails before the function",
			declaration: `job "{string}" status should be {status}`,
			fn:          func(context.Context, string, phase) error { panic("not called") },
			args:        []any{"build", "LATER"},
			wantErr:     errNoPhase,
			wantMsg:     `{status}: unknown phase: "LATER"`,
		},
		{
			name:        "an invalid doc string fails before the function",
			declaration: "the file is staged with {docstring}",
			fn:          func(context.Context, string) error { panic("not called") },
			args:        []any{&godog.DocString{}},
			wantErr:     errNoVersion,
			wantMsg:     "{docstring}: no version",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			got = nil
			b := NewBinder(resolver(map[string]string{"branch": "main"}), WithDecoder(readVariables), WithDecoder(parsePhase), WithDecoder(readVersion))
			bd := bindStep(t, b, tt.declaration, tt.fn)
			require.NoError(t, bd.err)

			// Act
			_, err := callStep(t, bd.step, tt.args...)

			// Assert
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.ErrorContains(t, err, tt.wantMsg)
				return
			}
			assert.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestMethodRefusesATypeWithoutADecoder(t *testing.T) {
	tests := []struct {
		name    string
		opts    []Option
		wantMsg string
	}{
		{name: "without its decoder", wantMsg: "its block cannot be a []runtime.variable"},
		{name: "with another decoder", opts: []Option{WithDecoder(parsePhase)}, wantMsg: "its block cannot be a []runtime.variable"},
		{name: "with its decoder", opts: []Option{WithDecoder(readVariables)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			b := NewBinder(nil, tt.opts...)

			// Act
			err := bindStep(t, b, "started with the variables {table}", func(context.Context, []variable) error { return nil }).err

			// Assert
			if tt.wantMsg == "" {
				assert.NoError(t, err)
				return
			}
			assert.ErrorContains(t, err, tt.wantMsg)
		})
	}
}
