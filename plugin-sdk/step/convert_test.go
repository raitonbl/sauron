package step

import (
	"math"
	"reflect"
	"regexp"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type status string

func TestConvert(t *testing.T) {
	tests := []struct {
		name    string
		value   any
		to      reflect.Type
		want    any
		wantErr string
	}{
		{name: "the same type", value: "x", to: typeOfString, want: "x"},
		{name: "a named string", value: "SUCCEEDED", to: reflect.TypeFor[status](), want: status("SUCCEEDED")},
		{name: "int64 to int", value: int64(42), to: reflect.TypeFor[int](), want: 42},
		{name: "a size to int64", value: Size(10), to: typeOfInt, want: int64(10)},
		{name: "any", value: 0.5, to: reflect.TypeFor[any](), want: 0.5},
		{name: "a duration", value: time.Minute, to: typeOfDuration, want: time.Minute},
		{name: "a decoded list", value: []any{int64(80), int64(443)}, to: reflect.TypeFor[[]int](), want: []int{80, 443}},
		{name: "an int that does not fit", value: int64(math.MaxInt32 + 1), to: reflect.TypeFor[int32](), wantErr: "does not fit a int32"},
		{name: "a string is not an int", value: "42", to: reflect.TypeFor[int](), wantErr: "a string cannot be a int"},
		{name: "a duration is not an int64", value: time.Minute, to: typeOfInt, wantErr: "a time.Duration cannot be a int64"},
		{name: "a bad list item", value: []any{"x"}, to: reflect.TypeFor[[]int](), wantErr: "item 0: step: a string cannot be a int"},
		{name: "no value", value: nil, to: typeOfString, wantErr: "no value for a string"},
		{name: "a string to a Glob", value: "release/*", to: reflect.TypeFor[Glob](), want: Glob{pattern: "release/*"}},
		{name: "a string to a regexp", value: `ok\s+`, to: reflect.TypeFor[*regexp.Regexp](), want: regexp.MustCompile(`ok\s+`)},
		{name: "a decoded list of globs", value: []any{"a*"}, to: reflect.TypeFor[[]Glob](), want: []Glob{{pattern: "a*"}}},
		{name: "a Glob stays one", value: Glob{pattern: "a*"}, to: reflect.TypeFor[Glob](), want: Glob{pattern: "a*"}},
		{name: "a string that is not a Glob", value: "release/[ab]", to: reflect.TypeFor[Glob](), wantErr: "unsupported glob"},
		{name: "a string that is not a regexp", value: "(", to: reflect.TypeFor[*regexp.Regexp](), wantErr: `"(" is not a *regexp.Regexp`},
		{name: "a string to any stays a string", value: "a*", to: reflect.TypeFor[any](), want: "a*"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got, err := Convert(tt.value, tt.to)

			// Assert
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got.Interface())
		})
	}
}
