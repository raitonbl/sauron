package expression

import (
	"reflect"
	"regexp"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/sauron/plugin-sdk/step"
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
		{name: "environment", want: Parameter{Name: "environment", Type: Custom}},
		{name: "replicas_2", want: Parameter{Name: "replicas_2", Type: Custom}},
		{name: "Environment", wantErr: "unknown placeholder {Environment}"},
		{name: "my-type", wantErr: "unknown placeholder {my-type}"},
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

func TestCheckCustomName(t *testing.T) {
	tests := []struct {
		name    string
		wantErr string
	}{
		{name: "environment"},
		{name: "replicas_2"},
		{name: "custom"},
		{name: "", wantErr: "is not a lowercase identifier"},
		{name: "Environment", wantErr: "is not a lowercase identifier"},
		{name: "1st", wantErr: "is not a lowercase identifier"},
		{name: "my-env", wantErr: "is not a lowercase identifier"},
		{name: "_env", wantErr: "is not a lowercase identifier"},
		{name: "string", wantErr: "{string} is a built-in placeholder"},
		{name: "enum", wantErr: "{enum} is a built-in placeholder"},
		{name: "table", wantErr: "{table} is a built-in placeholder"},
		{name: "docstring", wantErr: "{docstring} is a built-in placeholder"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			err := CheckCustomName(tt.name)

			// Assert
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
				return
			}
			assert.NoError(t, err)
		})
	}
}

func TestQuotable(t *testing.T) {
	tests := []struct {
		name string
		want bool
	}{
		{name: "string", want: true},
		{name: "url", want: true},
		{name: "glob", want: true},
		{name: "regexp", want: true},
		{name: "[]string", want: true},
		{name: "status"},
		{name: "enum"},
		{name: "int"},
		{name: "float"},
		{name: "bool"},
		{name: "duration"},
		{name: "date"},
		{name: "timestamp"},
		{name: "size"},
		{name: "[]int"},
		{name: "[]float"},
		{name: "[]bool"},
		{name: Custom},
		{name: "unknown"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := Quotable(tt.name)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}
