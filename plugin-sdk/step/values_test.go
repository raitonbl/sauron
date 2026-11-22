package step

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAssign(t *testing.T) {
	tests := []struct {
		name    string
		value   any
		out     any
		want    any
		wantMsg string
	}{
		{name: "a value", value: "1.0", out: new(string), want: "1.0"},
		{name: "a typed value", value: 5 * time.Minute, out: new(time.Duration), want: 5 * time.Minute},
		{name: "converted to the integer asked", value: int64(3), out: new(int), want: 3},
		{name: "a list", value: []string{"a", "b"}, out: new([]string), want: []string{"a", "b"}},
		{name: "not a pointer", value: "1.0", out: "", wantMsg: `step: value "tag": string is not a pointer`},
		{name: "a nil pointer", value: "1.0", out: (*string)(nil), wantMsg: "is not a pointer"},
		{name: "a value that does not convert", value: "x", out: new(int64), wantMsg: `step: value "tag": step:`},
		{name: "a string into a type that unmarshals text", value: "RUNNING", out: new(phase), want: phase("RUNNING")},
		{name: "a string into a named string that does not", value: "DONE", out: new(status), wantMsg: `step: value "tag": step: a string cannot be a step.status`},
		{name: "an int64 into a named int", value: int64(80), out: new(port), wantMsg: `step: value "tag": step: a int64 cannot be a step.port`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			err := Assign("tag", tt.value, tt.out)

			// Assert
			if tt.wantMsg != "" {
				require.ErrorContains(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
			switch out := tt.out.(type) {
			case *string:
				assert.Equal(t, tt.want, *out)
			case *time.Duration:
				assert.Equal(t, tt.want, *out)
			case *int:
				assert.Equal(t, tt.want, *out)
			case *[]string:
				assert.Equal(t, tt.want, *out)
			case *phase:
				assert.Equal(t, tt.want, *out)
			}
		})
	}
}

func TestAssignCopiesAList(t *testing.T) {
	// Arrange
	stored := []string{"a", "b"}
	var out []string

	// Act
	require.NoError(t, Assign("tags", stored, &out))
	out[0] = "changed"

	// Assert
	assert.Equal(t, []string{"a", "b"}, stored)
}

func TestNormalize(t *testing.T) {
	tests := []struct {
		name    string
		key     string
		value   any
		want    any
		wantErr error
		wantMsg string
	}{
		{name: "a string", key: "tag", value: "1.0", want: "1.0"},
		{name: "an int becomes an int64", key: "size", value: 3, want: int64(3)},
		{name: "a list", key: "tags", value: []string{"a"}, want: []string{"a"}},
		{name: "a key that is not a name", key: "my-tag", value: "1.0", wantErr: ErrKey},
		{name: "no placeholder's value", key: "ch", value: make(chan int), wantMsg: `step: value "ch": step:`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got, err := Normalize(tt.key, tt.value)

			// Assert
			switch {
			case tt.wantErr != nil:
				require.ErrorIs(t, err, tt.wantErr)
			case tt.wantMsg != "":
				require.ErrorContains(t, err, tt.wantMsg)
			default:
				require.NoError(t, err)
				assert.Equal(t, tt.want, got)
			}
		})
	}
}

func TestNormalizeCopiesAList(t *testing.T) {
	// Arrange
	set := []string{"a", "b"}

	// Act
	got, err := Normalize("tags", set)
	set[0] = "changed"

	// Assert
	require.NoError(t, err)
	assert.Equal(t, []string{"a", "b"}, got)
}
