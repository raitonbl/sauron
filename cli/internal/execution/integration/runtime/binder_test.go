package runtime

import (
	"context"
	"errors"
	"reflect"
	"regexp"
	"testing"
	"time"

	"github.com/cucumber/godog"
	messages "github.com/cucumber/messages/go/v34"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/plugin-sdk/step"
)

type ctxKey struct{}

type (
	status string
	label  string
)

var errUnknownStatus = errors.New("unknown status")

func (s *status) UnmarshalText(text []byte) error {
	switch v := status(text); v {
	case "OPEN", "CLOSED":
		*s = v
		return nil
	default:
		return errUnknownStatus
	}
}

func TestMethod(t *testing.T) {
	table := &godog.Table{Rows: []*messages.PickleTableRow{
		{Cells: []*messages.PickleTableCell{{Value: "name"}, {Value: "status"}}},
		{Cells: []*messages.PickleTableCell{{Value: "build"}, {Value: "SUCCEEDED"}}},
	}}
	var got []any
	tests := []struct {
		name        string
		declaration string
		fn          any
		args        []any
		want        []any
		wantMsg     string
		wantCtxVal  any
	}{
		{
			name:        "converts each value",
			declaration: `job "{string}" should take at most {duration}`,
			fn: func(_ context.Context, job string, limit time.Duration) error {
				got = []any{job, limit}
				return nil
			},
			args: []any{"build", "5m"},
			want: []any{"build", 5 * time.Minute},
		},
		{
			name:        "to a type that unmarshals text",
			declaration: "the merge request {int} is {status}",
			fn: func(_ context.Context, id int, s status) error {
				got = []any{id, s}
				return nil
			},
			args: []any{"42", "OPEN"},
			want: []any{42, status("OPEN")},
		},
		{
			name:        "a Table",
			declaration: "the jobs should be {table}",
			fn: func(_ context.Context, jobs step.Table) error {
				got = []any{jobs}
				return nil
			},
			args: []any{table},
			want: []any{step.Table{Header: []string{"name", "status"}, Rows: [][]string{{"build", "SUCCEEDED"}}}},
		},
		{
			name:        "a DocString",
			declaration: `the file "{string}" is staged with {docstring}`,
			fn: func(_ context.Context, path string, content step.DocString) error {
				got = []any{path, content}
				return nil
			},
			args: []any{"VERSION", &godog.DocString{Content: "1.0.0", MediaType: "text"}},
			want: []any{"VERSION", step.DocString{Content: "1.0.0", MediaType: "text"}},
		},
		{
			name:        "returns the function's context",
			declaration: `the project "{string}"`,
			fn: func(ctx context.Context, project string) (context.Context, error) {
				got = []any{project}
				return context.WithValue(ctx, ctxKey{}, project), nil
			},
			args:       []any{"group/x"},
			want:       []any{"group/x"},
			wantCtxVal: "group/x",
		},
		{
			name:        "returns the function's error",
			declaration: "a commit is pushed",
			fn:          func(context.Context) error { return errBoom },
			wantMsg:     "boom",
		},
		{
			name:        "a glob",
			declaration: `a branch matching "{glob}"`,
			fn: func(_ context.Context, g step.Glob) error {
				got = []any{g.String()}
				return nil
			},
			args: []any{"release/*"},
			want: []any{"release/*"},
		},
		{
			name:        "a regexp",
			declaration: `log should match "{regexp}"`,
			fn: func(_ context.Context, re *regexp.Regexp) error {
				got = []any{re.String()}
				return nil
			},
			args: []any{`ok\s+\d+`},
			want: []any{`ok\s+\d+`},
		},
		{
			name:        "a value that does not convert fails the step",
			declaration: `log should match "{regexp}"`,
			fn:          func(context.Context, *regexp.Regexp) error { panic("not called") },
			args:        []any{"(unclosed"},
			wantMsg:     `{regexp} "(unclosed"`,
		},
		{
			name:        "a value its type does not unmarshal fails the step",
			declaration: "the merge request {int} is {status}",
			fn:          func(context.Context, int, status) error { panic("not called") },
			args:        []any{"42", "MERGED"},
			wantMsg:     `{status}: step: "MERGED" is not a runtime.status: unknown status`,
		},
		{
			name:        "a glob that does not convert fails the step",
			declaration: `a branch matching "{glob}"`,
			fn:          func(context.Context, step.Glob) error { panic("not called") },
			args:        []any{"release/[ab]"},
			wantMsg:     `{glob} "release/[ab]": step: unsupported glob`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			got = nil
			bd := bindStep(t, NewBinder(nil), tt.declaration, tt.fn)
			require.NoError(t, bd.err)

			// Act
			ctx, err := callStep(t, bd.step, tt.args...)

			// Assert
			if tt.wantMsg != "" {
				assert.ErrorContains(t, err, tt.wantMsg)
				assert.Equal(t, t.Context(), ctx)
				return
			}
			assert.NoError(t, err)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.wantCtxVal, ctx.Value(ctxKey{}))
		})
	}
}

func TestMethodRefuses(t *testing.T) {
	tests := []struct {
		name        string
		declaration string
		fn          any
		wantMsg     string
	}{
		{"no function", "a commit is pushed", nil, `runtime: "a commit is pushed": no function`},
		{"not a function", "a commit is pushed", 42, "does not take a context first"},
		{"no context first", `job "{string}"`, func(string) error { return nil }, "does not take a context first"},
		{"another result", "a commit is pushed", func(context.Context) bool { return true }, "returns neither error nor (context.Context, error)"},
		{"more parameters than values", `job "{string}"`, func(context.Context, string, string) error { return nil }, "has 1 values, the function takes 2"},
		{"a parameter of another type", "took {duration}", func(context.Context, string) error { return nil }, "{duration} cannot be a string"},
		{"a glob is not a string", `branch "{glob}"`, func(context.Context, string) error { return nil }, "{glob} cannot be a string"},
		{"a named type with no decoder", "the merge request is {status}", func(context.Context, label) error { return nil }, "{status} cannot be a runtime.label"},
		{"a string to a named type with no decoder", `the project "{string}"`, func(context.Context, label) error { return nil }, "{string} cannot be a runtime.label"},
		{"godog's own table", "the jobs should be {table}", func(context.Context, *godog.Table) error { return nil }, "its block cannot be a *messages.PickleTable"},
		{"godog's own doc string", "staged with {docstring}", func(context.Context, *godog.DocString) error { return nil }, "its block cannot be a *messages.PickleDocString"},
		{"a table for a doc string", "staged with {docstring}", func(context.Context, step.Table) error { return nil }, "its block cannot be a step.Table"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			err := bindStep(t, NewBinder(nil), tt.declaration, tt.fn).err

			// Assert
			assert.ErrorContains(t, err, tt.wantMsg)
		})
	}
}

func TestBinderFills(t *testing.T) {
	table := &godog.Table{Rows: []*messages.PickleTableRow{
		{Cells: []*messages.PickleTableCell{{Value: "name"}, {Value: "value"}}},
		{Cells: []*messages.PickleTableCell{{Value: "ref"}, {Value: "{{ .branch }}"}}},
	}}
	filled := step.Table{Header: []string{"name", "value"}, Rows: [][]string{{"ref", "main"}}}
	values := map[string]string{"job": "build", "limit": "5m", "branch": "main", "sha": "abc", "pattern": `a[b]`}
	var got []any
	tests := []struct {
		name        string
		declaration string
		text        string
		fn          any
		args        []any
		want        []any
		wantMsg     string
	}{
		{
			name:        "a quoted value and a bare duration",
			declaration: `job "{string}" should take at most {duration}`,
			text:        `job "{{ .job }}" should take at most {{ .limit }}`,
			fn: func(_ context.Context, job string, limit time.Duration) error {
				got = []any{job, limit}
				return nil
			},
			want: []any{"build", 5 * time.Minute},
		},
		{
			name:        "filled after the quotes' escapes are removed",
			declaration: `log should contain "{string}"`,
			text:        `log should contain "built {{ .sha }}"`,
			fn: func(_ context.Context, text string) error {
				got = []any{text}
				return nil
			},
			want: []any{"built abc"},
		},
		{
			name:        "a filled value is still checked",
			declaration: `log should match "{regexp}"`,
			text:        `log should match "({{ .job }}"`,
			fn:          func(context.Context, *regexp.Regexp) error { panic("not called") },
			wantMsg:     `{regexp} "({{ .job }}"`,
		},
		{
			name:        "a glob is checked once filled",
			declaration: `a branch matching "{glob}"`,
			text:        `a branch matching "{{ .pattern }}/*"`,
			fn:          func(context.Context, step.Glob) error { panic("not called") },
			wantMsg:     `{glob} "{{ .pattern }}/*": step: unsupported glob`,
		},
		{
			name:        "each table cell",
			declaration: "started with the variables {table}",
			fn: func(_ context.Context, vars step.Table) error {
				got = []any{vars}
				return nil
			},
			args: []any{table},
			want: []any{filled},
		},
		{
			name:        "the doc string",
			declaration: `the file "{string}" is staged with {docstring}`,
			fn: func(_ context.Context, path string, doc step.DocString) error {
				got = []any{path, doc}
				return nil
			},
			args: []any{"VERSION", &godog.DocString{Content: "{{ .sha }}"}},
			want: []any{"VERSION", step.DocString{Content: "abc"}},
		},
		{
			name:        "a value it cannot fill fails the step",
			declaration: `job "{string}"`,
			fn:          func(context.Context, string) error { return nil },
			args:        []any{"{{ .missing }}"},
			wantMsg:     "no value",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			got = nil
			bd := bindStep(t, NewBinder(resolver(values)), tt.declaration, tt.fn)
			require.NoError(t, bd.err)
			expr := bd.regexp
			args := tt.args
			if tt.text != "" {
				m := regexp.MustCompile(expr).FindStringSubmatch(tt.text)
				require.NotNil(t, m, "%q does not match %q", tt.text, expr)
				for _, c := range m[1:] {
					args = append(args, c)
				}
			}

			// Act
			_, err := callStep(t, bd.step, args...)

			// Assert
			if tt.wantMsg != "" {
				assert.ErrorContains(t, err, tt.wantMsg)
				return
			}
			assert.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestBinderFillsTheRunContext(t *testing.T) {
	rc := RunContext{Date: time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC), HTTPServers: map[string]string{"nexus": "https://nexus.local"}}
	var got []any
	tests := []struct {
		name        string
		declaration string
		fn          any
		args        []any
		want        []any
	}{
		{
			name:        "a capture and the doc string",
			declaration: `the file "{string}" is staged with {docstring}`,
			fn: func(_ context.Context, path string, doc step.DocString) error {
				got = []any{path, doc}
				return nil
			},
			args: []any{"{{ .HTTP.Servers.nexus.URL }}", &godog.DocString{Content: "{{ .HTTP.Servers.nexus.URL }}/{{ .Date.Year }}"}},
			want: []any{"https://nexus.local", step.DocString{Content: "https://nexus.local/2026"}},
		},
		{
			name:        "a table cell",
			declaration: "started with the variables {table}",
			fn: func(_ context.Context, vars step.Table) error {
				got = []any{vars}
				return nil
			},
			args: []any{&godog.Table{Rows: []*messages.PickleTableRow{
				{Cells: []*messages.PickleTableCell{{Value: "name"}, {Value: "value"}}},
				{Cells: []*messages.PickleTableCell{{Value: "url"}, {Value: "{{ .HTTP.Servers.nexus.URL }}/{{ .Date.Month }}"}}},
			}}},
			want: []any{step.Table{Header: []string{"name", "value"}, Rows: [][]string{{"url", "https://nexus.local/12"}}}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			got = nil
			bd := bindStep(t, NewBinder(NewResolver(NewState(), rc)), tt.declaration, tt.fn)
			require.NoError(t, bd.err)

			// Act
			_, err := callStep(t, bd.step, tt.args...)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestBinderStepScope(t *testing.T) {
	tests := []struct {
		name    string
		fn      any
		args    []any
		want    []string
		wantErr error
	}{
		{name: "around the function", fn: func(context.Context, string) error { return nil }, args: []any{"x"}, want: []string{"begin", "fill", "call", "end"}},
		{name: "ends after a failure", fn: func(context.Context, string) error { return errBoom }, args: []any{"x"}, want: []string{"begin", "fill", "call", "end"}, wantErr: errBoom},
		{name: "ends after a value that does not fill", fn: func(context.Context, string) error { return nil }, args: []any{"{{"}, want: []string{"begin", "fill", "end"}, wantErr: errBoom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var events []string
			resolve := func(_ context.Context, text string) (string, error) {
				events = append(events, "fill")
				if text == "{{" {
					return "", errBoom
				}
				return text, nil
			}
			b := NewBinder(resolve, WithStepScope(
				func() { events = append(events, "begin") },
				func() { events = append(events, "end") },
			))
			fn := reflect.ValueOf(tt.fn)
			bd := bindStep(t, b, `job "{string}"`, reflect.MakeFunc(fn.Type(), func(in []reflect.Value) []reflect.Value {
				events = append(events, "call")
				return fn.Call(in)
			}).Interface())
			require.NoError(t, bd.err)

			// Act
			_, err := callStep(t, bd.step, tt.args...)

			// Assert
			assert.Equal(t, tt.want, events)
			assert.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestInvokerFunc(t *testing.T) {
	tests := []struct {
		name    string
		args    []any
		fnErr   error
		want    []any
		wantMsg string
	}{
		{name: "the values, filled and converted", args: []any{"{{ .job }}", "{{ .limit }}"}, want: []any{"build", 5 * time.Minute}},
		{name: "the function's error", args: []any{"x", "1m"}, fnErr: errBoom, want: []any{"x", time.Minute}, wantMsg: "boom"},
		{name: "a value that does not fill", args: []any{"{{ .missing }}", "1m"}, wantMsg: "no value"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var got []any
			b := NewBinder(resolver(map[string]string{"job": "build", "limit": "5m"}))
			step, err := b.StepFunc(declare(t, `job "{string}" should take at most {duration}`, builtinTypes(t)), InvokerFunc(func(_ context.Context, values []any) error {
				got = values
				return tt.fnErr
			}))
			require.NoError(t, err)

			// Act
			ctx, err := callStep(t, step, tt.args...)

			// Assert
			assert.Equal(t, t.Context(), ctx)
			assert.Equal(t, tt.want, got)
			if tt.wantMsg != "" {
				assert.ErrorContains(t, err, tt.wantMsg)
				return
			}
			assert.NoError(t, err)
		})
	}
}
