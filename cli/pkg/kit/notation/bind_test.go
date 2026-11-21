package notation

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/cucumber/godog"
	messages "github.com/cucumber/messages/go/v34"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type ctxKey struct{}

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
			name:        "to the parameter's own type",
			declaration: "the merge request {int} is {status}",
			fn: func(_ context.Context, id int, s status) error {
				got = []any{id, s}
				return nil
			},
			args: []any{"42", "OPEN"},
			want: []any{42, status("OPEN")},
		},
		{
			name:        "godog's own table as is",
			declaration: "the jobs should be {table}",
			fn: func(_ context.Context, jobs *godog.Table) error {
				got = []any{jobs}
				return nil
			},
			args: []any{table},
			want: []any{table},
		},
		{
			name:        "a Table",
			declaration: "the jobs should be {table}",
			fn: func(_ context.Context, jobs Table) error {
				got = []any{jobs}
				return nil
			},
			args: []any{table},
			want: []any{Table{Header: []string{"name", "status"}, Rows: [][]string{{"build", "SUCCEEDED"}}}},
		},
		{
			name:        "a DocString",
			declaration: "the file {string} is staged with {docstring}",
			fn: func(_ context.Context, path string, content DocString) error {
				got = []any{path, content}
				return nil
			},
			args: []any{"VERSION", &godog.DocString{Content: "1.0.0", MediaType: "text"}},
			want: []any{"VERSION", DocString{Content: "1.0.0", MediaType: "text"}},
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
			name:        "a value that does not convert fails the step",
			declaration: "log should match {regexp}",
			fn:          func(context.Context, string) error { return nil },
			args:        []any{"(unclosed"},
			wantErr:     `{regexp} "(unclosed"`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			got = nil
			_, step, err := Bind(tt.declaration, tt.fn)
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
		{"a bad declaration", "job {name}", func(context.Context, string) error { return nil }, "unknown placeholder {name}"},
		{"not a function", "a commit is pushed", 42, "does not take a context first"},
		{"no context first", "job {string}", func(string) error { return nil }, "does not take a context first"},
		{"another result", "a commit is pushed", func(context.Context) bool { return true }, "returns neither error nor (context.Context, error)"},
		{"a parameter of another type", "took {duration}", func(context.Context, string) error { return nil }, "{duration} cannot be a string"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			_, _, err := Bind(tt.declaration, tt.fn)

			// Assert
			assert.ErrorContains(t, err, tt.wantErr)
		})
	}
}

func TestMustBind(t *testing.T) {
	expr, step := MustBind("a commit is pushed", func(context.Context) error { return nil })
	assert.Equal(t, "^a commit is pushed$", expr)
	assert.NotNil(t, step)
	assert.Panics(t, func() { MustBind("a commit is pushed", 42) })
}

func TestCheck(t *testing.T) {
	assert.NoError(t, Check("job {string}", reflect.TypeOf(func(context.Context, string) error { return nil })))
	assert.ErrorContains(t, Check("job {name}", reflect.TypeOf(func(context.Context) error { return nil })), "unknown placeholder")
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
