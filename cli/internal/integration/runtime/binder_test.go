package runtime

import (
	"context"
	"errors"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/cucumber/godog"
	messages "github.com/cucumber/messages/go/v34"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/plugin-sdk/step"
)

type ctxKey struct{}

// status unmarshals from text, OPEN or CLOSED; label is a named string that does not.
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

func TestBind(t *testing.T) {
	errBoom := errors.New("boom")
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
		wantErr     string
		wantCtx     bool
	}{
		{
			name:        "converts each value",
			declaration: "job {string} should take at most {duration}",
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
			declaration: "the file {string} is staged with {docstring}",
			fn: func(_ context.Context, path string, content step.DocString) error {
				got = []any{path, content}
				return nil
			},
			args: []any{"VERSION", &godog.DocString{Content: "1.0.0", MediaType: "text"}},
			want: []any{"VERSION", step.DocString{Content: "1.0.0", MediaType: "text"}},
		},
		{
			name:        "returns the function's context",
			declaration: "the project {string}",
			fn: func(ctx context.Context, project string) (context.Context, error) {
				got = []any{project}
				return context.WithValue(ctx, ctxKey{}, project), nil
			},
			args:    []any{"group/x"},
			want:    []any{"group/x"},
			wantCtx: true,
		},
		{
			name:        "returns the function's error",
			declaration: "a commit is pushed",
			fn:          func(context.Context) error { return errBoom },
			wantErr:     "boom",
		},
		{
			name:        "a glob",
			declaration: "a branch matching {glob}",
			fn: func(_ context.Context, g step.Glob) error {
				got = []any{g.String()}
				return nil
			},
			args: []any{"release/*"},
			want: []any{"release/*"},
		},
		{
			name:        "a regexp",
			declaration: "log should match {regexp}",
			fn: func(_ context.Context, re *regexp.Regexp) error {
				got = []any{re.String()}
				return nil
			},
			args: []any{`ok\s+\d+`},
			want: []any{`ok\s+\d+`},
		},
		{
			name:        "a value that does not convert fails the step",
			declaration: "log should match {regexp}",
			fn:          func(context.Context, *regexp.Regexp) error { panic("not called") },
			args:        []any{"(unclosed"},
			wantErr:     `{regexp} "(unclosed"`,
		},
		{
			name:        "a value its type does not unmarshal fails the step",
			declaration: "the merge request {int} is {status}",
			fn:          func(context.Context, int, status) error { panic("not called") },
			args:        []any{"42", "MERGED"},
			wantErr:     `{status}: step: "MERGED" is not a runtime.status: unknown status`,
		},
		{
			name:        "a glob that does not convert fails the step",
			declaration: "a branch matching {glob}",
			fn:          func(context.Context, step.Glob) error { panic("not called") },
			args:        []any{"release/[ab]"},
			wantErr:     `{glob} "release/[ab]": step: unsupported glob`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			got = nil
			_, step, err := NewBinder(nil).Bind(tt.declaration, tt.fn)
			require.NoError(t, err)
			in := []any{t.Context()}

			// Act
			out := callStep(step, append(in, tt.args...))

			// Assert
			ctx, _ := out[0].(context.Context)
			if tt.wantErr != "" {
				assert.ErrorContains(t, out[1].(error), tt.wantErr)
				assert.Equal(t, t.Context(), ctx)
				return
			}
			assert.Nil(t, out[1])
			assert.Equal(t, tt.want, got)
			if tt.wantCtx {
				assert.Equal(t, "group/x", ctx.Value(ctxKey{}))
			} else {
				assert.Equal(t, t.Context(), ctx)
			}
		})
	}
}

func TestBindRefuses(t *testing.T) {
	tests := []struct {
		name        string
		declaration string
		fn          any
		wantErr     string
	}{
		{"a bad declaration", "job {Name}", func(context.Context, string) error { return nil }, "unknown placeholder {Name}"},
		{"a custom placeholder", "job {name}", func(context.Context, string) error { return nil }, "{name} is not a type the configuration defines"},
		{"not a function", "a commit is pushed", 42, "does not take a context first"},
		{"no context first", "job {string}", func(string) error { return nil }, "does not take a context first"},
		{"another result", "a commit is pushed", func(context.Context) bool { return true }, "returns neither error nor (context.Context, error)"},
		{"more parameters than values", "job {string}", func(context.Context, string, string) error { return nil }, "has 1 values, the function takes 2"},
		{"a parameter of another type", "took {duration}", func(context.Context, string) error { return nil }, "{duration} cannot be a string"},
		{"a glob is not a string", "branch {glob}", func(context.Context, string) error { return nil }, "{glob} cannot be a string"},
		{"a named type with no decoder", "the merge request is {status}", func(context.Context, label) error { return nil }, "{status} cannot be a runtime.label"},
		{"a string to a named type with no decoder", "the project {string}", func(context.Context, label) error { return nil }, "{string} cannot be a runtime.label"},
		{"godog's own table", "the jobs should be {table}", func(context.Context, *godog.Table) error { return nil }, "its block cannot be a *messages.PickleTable"},
		{"godog's own doc string", "staged with {docstring}", func(context.Context, *godog.DocString) error { return nil }, "its block cannot be a *messages.PickleDocString"},
		{"a table for a doc string", "staged with {docstring}", func(context.Context, step.Table) error { return nil }, "its block cannot be a step.Table"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			_, _, err := NewBinder(nil).Bind(tt.declaration, tt.fn)

			// Assert
			assert.ErrorContains(t, err, tt.wantErr)
		})
	}
}

func TestBinderMustBind(t *testing.T) {
	b := NewBinder(nil)
	expr, step := b.MustBind("a commit is pushed", func(context.Context) error { return nil })
	assert.Equal(t, "^a commit is pushed$", expr)
	assert.NotNil(t, step)
	assert.Panics(t, func() { b.MustBind("a commit is pushed", 42) })
}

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
		wantErr     string
	}{
		{
			name:        "a quoted value and a bare duration",
			declaration: "job {string} should take at most {duration}",
			text:        `job "{{ .job }}" should take at most {{ .limit }}`,
			fn: func(_ context.Context, job string, limit time.Duration) error {
				got = []any{job, limit}
				return nil
			},
			want: []any{"build", 5 * time.Minute},
		},
		{
			name:        "filled after the quotes' escapes are removed",
			declaration: "log should contain {string}",
			text:        `log should contain "built {{ .sha }}"`,
			fn: func(_ context.Context, text string) error {
				got = []any{text}
				return nil
			},
			want: []any{"built abc"},
		},
		{
			name:        "a filled value is still checked",
			declaration: "log should match {regexp}",
			text:        `log should match "({{ .job }}"`,
			fn:          func(context.Context, *regexp.Regexp) error { panic("not called") },
			wantErr:     `{regexp} "({{ .job }}"`,
		},
		{
			name:        "a glob is checked once filled",
			declaration: "a branch matching {glob}",
			text:        `a branch matching "{{ .pattern }}/*"`,
			fn:          func(context.Context, step.Glob) error { panic("not called") },
			wantErr:     `{glob} "{{ .pattern }}/*": step: unsupported glob`,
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
			declaration: "the file {string} is staged with {docstring}",
			fn: func(_ context.Context, path string, doc step.DocString) error {
				got = []any{path, doc}
				return nil
			},
			args: []any{"VERSION", &godog.DocString{Content: "{{ .sha }}"}},
			want: []any{"VERSION", step.DocString{Content: "abc"}},
		},
		{
			name:        "a value it cannot fill fails the step",
			declaration: "job {string}",
			fn:          func(context.Context, string) error { return nil },
			args:        []any{"{{ .missing }}"},
			wantErr:     "no value",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			got = nil
			expr, step, err := NewBinder(resolver(values)).Bind(tt.declaration, tt.fn)
			require.NoError(t, err)
			args := tt.args
			if tt.text != "" {
				m := regexp.MustCompile(expr).FindStringSubmatch(tt.text)
				require.NotNil(t, m, "%q does not match %q", tt.text, expr)
				for _, c := range m[1:] {
					args = append(args, c)
				}
			}

			// Act
			out := callStep(step, append([]any{t.Context()}, args...))

			// Assert
			if tt.wantErr != "" {
				assert.ErrorContains(t, out[1].(error), tt.wantErr)
				return
			}
			assert.Nil(t, out[1])
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestBinderStepScope(t *testing.T) {
	errBoom := errors.New("boom")
	tests := []struct {
		name     string
		beginErr error
		fn       any
		args     []any
		want     []string
		wantErr  error
	}{
		{name: "around the function", fn: func(context.Context, string) error { return nil }, args: []any{"x"}, want: []string{"begin", "fill", "call", "end"}},
		{name: "ends after a failure", fn: func(context.Context, string) error { return errBoom }, args: []any{"x"}, want: []string{"begin", "fill", "call", "end"}, wantErr: errBoom},
		{name: "ends after a value that does not fill", fn: func(context.Context, string) error { return nil }, args: []any{"{{"}, want: []string{"begin", "fill", "end"}, wantErr: errBoom},
		{name: "a begin that fails fails the step", beginErr: errBoom, fn: func(context.Context, string) error { return nil }, args: []any{"x"}, want: []string{"begin"}, wantErr: errBoom},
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
				func() error { events = append(events, "begin"); return tt.beginErr },
				func() { events = append(events, "end") },
			))
			fn := reflect.ValueOf(tt.fn)
			_, step := b.MustBind("job {string}", reflect.MakeFunc(fn.Type(), func(in []reflect.Value) []reflect.Value {
				events = append(events, "call")
				return fn.Call(in)
			}).Interface())

			// Act
			out := callStep(step, append([]any{t.Context()}, tt.args...))

			// Assert
			assert.Equal(t, tt.want, events)
			err, _ := out[1].(error)
			assert.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestBinderStepFunc(t *testing.T) {
	errBoom := errors.New("boom")
	tests := []struct {
		name    string
		args    []any
		fnErr   error
		want    []any
		wantErr string
	}{
		{name: "the values, filled and converted", args: []any{"{{ .job }}", "{{ .limit }}"}, want: []any{"build", 5 * time.Minute}},
		{name: "the function's error", args: []any{"x", "1m"}, fnErr: errBoom, want: []any{"x", time.Minute}, wantErr: "boom"},
		{name: "a value that does not fill", args: []any{"{{ .missing }}", "1m"}, wantErr: "no value"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var got []any
			b := NewBinder(resolver(map[string]string{"job": "build", "limit": "5m"}))
			step := b.StepFunc(MustParse("job {string} should take at most {duration}"), func(_ context.Context, values []any) error {
				got = values
				return tt.fnErr
			})

			// Act
			out := callStep(step, append([]any{t.Context()}, tt.args...))

			// Assert
			assert.Equal(t, t.Context(), out[0])
			assert.Equal(t, tt.want, got)
			if tt.wantErr != "" {
				assert.ErrorContains(t, out[1].(error), tt.wantErr)
				return
			}
			assert.Nil(t, out[1])
		})
	}
}

// callStep calls step the way godog does, with its arguments as they are.
func callStep(step any, args []any) []any {
	in := make([]reflect.Value, len(args))
	for i, a := range args {
		in[i] = reflect.ValueOf(a)
	}
	out := reflect.ValueOf(step).Call(in)
	return []any{out[0].Interface(), out[1].Interface()}
}
