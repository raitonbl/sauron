package expression

import (
	"reflect"
	"regexp"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/plugin-sdk/step"
)

func TestParameterOf(t *testing.T) {
	tests := []struct {
		name    string
		want    Parameter
		goType  reflect.Type
		wantErr string
	}{
		{name: "string", want: Parameter{Name: "string", Type: "string"}, goType: reflect.TypeFor[string]()},
		{name: "glob", want: Parameter{Name: "glob", Type: "glob"}, goType: reflect.TypeFor[step.Glob]()},
		{name: "regexp", want: Parameter{Name: "regexp", Type: "regexp"}, goType: reflect.TypeFor[*regexp.Regexp]()},
		{name: "duration", want: Parameter{Name: "duration", Type: "duration"}, goType: reflect.TypeFor[time.Duration]()},
		{name: "[]int", want: Parameter{Name: "[]int", Type: "[]int"}, goType: reflect.TypeFor[[]int64]()},
		{name: "enum:AUTO,MANUAL", want: Parameter{Name: "enum:AUTO,MANUAL", Type: "enum", Choices: []string{"AUTO", "MANUAL"}}, goType: reflect.TypeFor[string]()},
		{name: "enum:a.b", want: Parameter{Name: "enum:a.b", Type: "enum", Choices: []string{"a.b"}}, goType: reflect.TypeFor[string]()},
		{name: "enum:AUTO,", wantErr: "{enum} has an empty value"},
		{name: "enum", wantErr: "unknown placeholder {enum}"},
		{name: "name", wantErr: "unknown placeholder {name}"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got, err := parameterOf(tt.name)

			// Assert
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.goType, got.GoType())
		})
	}
}

func TestNames(t *testing.T) {
	// Act
	names := Names()

	// Assert
	assert.IsIncreasing(t, names)
	assert.Contains(t, names, "glob")
	assert.Contains(t, names, "enum")
	for _, name := range names {
		got, ok := GoType(name)
		assert.True(t, ok, name)
		assert.NotNil(t, got, name)
	}
	_, ok := GoType("name")
	assert.False(t, ok)
}
