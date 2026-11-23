package config

import (
	"math"
	"testing"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

//go:fix inline
func ptr[T any](v T) *T { return new(v) }

func TestConfigurationValidateTypes(t *testing.T) {
	tests := []struct {
		name    string
		types   map[string]Type
		wantErr string
	}{
		{name: "none"},
		{
			name: "every simple type with its keywords",
			types: map[string]Type{
				"environment": {Type: TypeString, Enum: []any{"dev", "prod"}, Pattern: "^[a-z]+$", MinLength: new(2), MaxLength: new(8), Format: "hostname", Description: "Where.", Examples: []any{"dev"}},
				"replicas":    {Type: TypeInteger, Minimum: new(1.0), Maximum: new(5.0), Enum: []any{1, 3, 5}, Examples: []any{3}},
				"ratio":       {Type: TypeNumber, ExclusiveMinimum: new(0.0), ExclusiveMaximum: new(1.0), Examples: []any{0.5}},
				"dry_run":     {Type: TypeBoolean, Enum: []any{true}},
			},
		},
		{name: "no type", types: map[string]Type{"env": {}}, wantErr: `type "env": type is required: string, integer, number or boolean`},
		{name: "an object", types: map[string]Type{"env": {Type: "object"}}, wantErr: `type "env": type "object" is not string, integer, number or boolean`},
		{name: "an array", types: map[string]Type{"env": {Type: "array"}}, wantErr: `type "env": type "array" is not string, integer, number or boolean`},
		{name: "an unknown keyword", types: map[string]Type{"env": {Type: TypeString, Unknown: map[string]any{"properties": map[string]any{}, "items": 1}}}, wantErr: `type "env": unknown keywords items, properties`},
		{name: "a name that is not a lowercase identifier", types: map[string]Type{"my-env": {Type: TypeString}}, wantErr: `type "my-env": "my-env" is not a lowercase identifier`},
		{name: "a name that shadows a built-in", types: map[string]Type{"string": {Type: TypeString}}, wantErr: `type "string": {string} is a built-in placeholder`},
		{name: "a name that shadows a block", types: map[string]Type{"table": {Type: TypeString}}, wantErr: `type "table": {table} is a built-in placeholder`},
		{name: "a format on any type", types: map[string]Type{"n": {Type: TypeInteger, Format: "int64"}, "b": {Type: TypeBoolean, Format: "flag"}}},
		{name: "a string keyword on a number", types: map[string]Type{"n": {Type: TypeNumber, Pattern: "x", MinLength: new(1), MaxLength: new(2)}}, wantErr: `type "n": maxLength, minLength, pattern apply only to a string`},
		{name: "a number keyword on a string", types: map[string]Type{"s": {Type: TypeString, Minimum: new(1.0), ExclusiveMaximum: new(2.0)}}, wantErr: `type "s": exclusiveMaximum, minimum apply only to an integer or a number`},
		{name: "a pattern that does not compile", types: map[string]Type{"s": {Type: TypeString, Pattern: "("}}, wantErr: `type "s": pattern "(": error parsing regexp`},
		{name: "a negative length", types: map[string]Type{"s": {Type: TypeString, MinLength: new(-1)}}, wantErr: `type "s": minLength -1 is negative`},
		{name: "lengths that leave no value", types: map[string]Type{"s": {Type: TypeString, MinLength: new(3), MaxLength: new(2)}}, wantErr: `type "s": minLength 3 is greater than maxLength 2`},
		{name: "bounds that leave no value", types: map[string]Type{"n": {Type: TypeInteger, Minimum: new(3.0), Maximum: new(2.0)}}, wantErr: `type "n": minimum 3 and maximum 2 leave no value`},
		{name: "equal exclusive bounds", types: map[string]Type{"n": {Type: TypeNumber, ExclusiveMinimum: new(3.0), ExclusiveMaximum: new(3.0)}}, wantErr: `type "n": exclusiveMinimum 3 and exclusiveMaximum 3 leave no value`},
		{name: "a bound equal to an exclusive one", types: map[string]Type{"n": {Type: TypeNumber, Minimum: new(3.0), ExclusiveMaximum: new(3.0)}}, wantErr: `type "n": minimum 3 and exclusiveMaximum 3 leave no value`},
		{name: "the tighter of two lower bounds", types: map[string]Type{"n": {Type: TypeNumber, Minimum: new(1.0), ExclusiveMinimum: new(4.0), Maximum: new(3.0)}}, wantErr: `type "n": exclusiveMinimum 4 and maximum 3 leave no value`},
		{name: "bounds that leave no integer", types: map[string]Type{"n": {Type: TypeInteger, ExclusiveMinimum: new(3.0), ExclusiveMaximum: new(4.0)}}, wantErr: `type "n": exclusiveMinimum 3 and exclusiveMaximum 4 leave no value`},
		{name: "bounds that leave one integer", types: map[string]Type{"n": {Type: TypeInteger, Minimum: new(2.5), Maximum: new(3.5)}}},
		{name: "equal inclusive bounds", types: map[string]Type{"n": {Type: TypeNumber, Minimum: new(3.0), Maximum: new(3.0)}}},
		{name: "a bound that is not a number", types: map[string]Type{"n": {Type: TypeNumber, Minimum: new(math.NaN()), Enum: []any{1}}}, wantErr: `type "n": minimum NaN is not a finite number`},
		{name: "an infinite bound", types: map[string]Type{"n": {Type: TypeNumber, ExclusiveMaximum: new(math.Inf(1))}}, wantErr: `type "n": exclusiveMaximum +Inf is not a finite number`},
		{name: "an enum value that is not a finite number", types: map[string]Type{"n": {Type: TypeNumber, Enum: []any{math.NaN()}}}, wantErr: `type "n": enum: NaN: not a finite number`},
		{name: "an enum value of another type", types: map[string]Type{"n": {Type: TypeInteger, Enum: []any{1, "two"}}}, wantErr: `type "n": enum: two: not an integer`},
		{name: "an enum value the type's constraints refuse", types: map[string]Type{"s": {Type: TypeString, Enum: []any{"abc", "a"}, MinLength: new(3)}}, wantErr: `type "s": enum: a: shorter than 3 characters`},
		{name: "an enum value the type's pattern refuses", types: map[string]Type{"s": {Type: TypeString, Enum: []any{"A"}, Pattern: "^[a-z]+$"}}, wantErr: `type "s": enum: A: does not match ^[a-z]+$`},
		{name: "an enum value the type's bounds refuse", types: map[string]Type{"n": {Type: TypeInteger, Enum: []any{1, 9}, Maximum: new(5.0)}}, wantErr: `type "n": enum: 9: greater than 5`},
		{name: "an empty enum", types: map[string]Type{"s": {Type: TypeString, Enum: []any{}}}, wantErr: `type "s": enum is empty: it leaves no value`},
		{name: "an empty enum value", types: map[string]Type{"s": {Type: TypeString, Enum: []any{"a", ""}}}, wantErr: `type "s": enum: an empty value`},
		{name: "an example the type refuses", types: map[string]Type{"n": {Type: TypeInteger, Minimum: new(1.0), Examples: []any{0}}}, wantErr: `type "n": examples: 0: less than 1`},
		{
			name:    "every problem at once, by name",
			types:   map[string]Type{"b": {Type: "object"}, "a": {}},
			wantErr: "config: invalid: type \"a\": type is required: string, integer, number or boolean\ntype \"b\": type \"object\"",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			cfg := Configuration{Types: tt.types, HTTP: HTTP{Download: Download{MaxAttempts: 1}}, Registries: Registries{Container: ContainerRegistry{Provider: ProviderDocker}}}

			// Act
			err := cfg.validate(afero.NewMemMapFs(), "SAURON")

			// Assert
			if tt.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, ErrInvalid)
			assert.ErrorContains(t, err, tt.wantErr)
		})
	}
}

func TestTypeChecker(t *testing.T) {
	environment := Type{Type: TypeString, Enum: []any{"dev", "prod"}}
	name := Type{Type: TypeString, Pattern: "^[a-z]+$", MinLength: new(2), MaxLength: new(4)}
	replicas := Type{Type: TypeInteger, Minimum: new(1.0), Maximum: new(5.0)}
	ratio := Type{Type: TypeNumber, ExclusiveMinimum: new(0.0), ExclusiveMaximum: new(1.0)}
	tests := []struct {
		name    string
		typ     Type
		value   any
		wantErr string
	}{
		{name: "an enum value", typ: environment, value: "prod"},
		{name: "a value outside the enum", typ: environment, value: "qa", wantErr: "not one of dev, prod"},
		{name: "a string of the right length and pattern", typ: name, value: "abc"},
		{name: "a string counted in characters", typ: Type{Type: TypeString, MaxLength: new(2)}, value: "éé"},
		{name: "a string too short", typ: name, value: "a", wantErr: "shorter than 2 characters"},
		{name: "a string too long", typ: name, value: "abcde", wantErr: "longer than 4 characters"},
		{name: "a string that does not match", typ: name, value: "ab1", wantErr: "does not match ^[a-z]+$"},
		{name: "a string that is not one", typ: name, value: int64(1), wantErr: "not a string"},
		{name: "an integer within bounds", typ: replicas, value: int64(5)},
		{name: "an integer below the minimum", typ: replicas, value: int64(0), wantErr: "less than 1"},
		{name: "an integer above the maximum", typ: replicas, value: int64(6), wantErr: "greater than 5"},
		{name: "an integer that is not one", typ: replicas, value: 2.5, wantErr: "not an integer"},
		{name: "an integer in its enum", typ: Type{Type: TypeInteger, Enum: []any{1, 3}}, value: int64(3)},
		{name: "an integer outside its enum", typ: Type{Type: TypeInteger, Enum: []any{1, 3}}, value: int64(2), wantErr: "not one of 1, 3"},
		{name: "a number within exclusive bounds", typ: ratio, value: 0.5},
		{name: "a number at the exclusive minimum", typ: ratio, value: 0.0, wantErr: "not greater than 0"},
		{name: "a number at the exclusive maximum", typ: ratio, value: int64(1), wantErr: "not less than 1"},
		{name: "a number that is not one", typ: ratio, value: "0.5", wantErr: "not a number"},
		{name: "a number in its enum, written as an integer", typ: Type{Type: TypeNumber, Enum: []any{1, 2.5}}, value: 1.0},
		{name: "a boolean", typ: Type{Type: TypeBoolean}, value: true},
		{name: "a boolean outside its enum", typ: Type{Type: TypeBoolean, Enum: []any{true}}, value: false, wantErr: "not one of true"},
		{name: "a boolean that is not one", typ: Type{Type: TypeBoolean}, value: "true", wantErr: "not a boolean"},
		{name: "an integer beyond 2^53, compared exactly", typ: Type{Type: TypeInteger, Maximum: new(9007199254740992.0)}, value: int64(9007199254740993), wantErr: "greater than 9.007199254740992e+15"},
		{name: "an integer beyond 2^53 outside its enum", typ: Type{Type: TypeInteger, Enum: []any{9007199254740993}}, value: int64(9007199254740992), wantErr: "not one of 9007199254740993"},
		{name: "an integer beyond 2^53 in its enum", typ: Type{Type: TypeInteger, Enum: []any{uint64(9007199254740993)}}, value: int64(9007199254740993)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			check := tt.typ.Checker()

			// Act
			err := check(tt.value)

			// Assert
			if tt.wantErr != "" {
				assert.EqualError(t, err, tt.wantErr)
				return
			}
			assert.NoError(t, err)
		})
	}
}
