package config

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReadParameters(t *testing.T) {
	types := map[string]Type{"replicas": {Type: TypeInteger, Maximum: new(5.0), Description: "Pods."}}
	tests := []struct {
		name    string
		file    string
		data    string
		want    map[string]Parameter
		wantErr string
	}{
		{
			name: "YAML, a definition and a $ref",
			file: "parameters.yaml",
			data: "apiVersion: sauron.raitonbl.github.io/v1alpha1\nkind: Parameters\nspec:\n  env: {type: string, enum: [dev, prod], default: dev}\n  pods: {$ref: replicas, default: 2, description: Pods in production.}\n",
			want: map[string]Parameter{
				"env":  {Type: Type{Type: TypeString, Enum: []any{"dev", "prod"}}, Default: "dev"},
				"pods": {Type: Type{Type: TypeInteger, Maximum: new(5.0), Description: "Pods in production."}, Default: 2},
			},
		},
		{
			name: "JSON, a $ref keeps its type's description",
			file: "parameters.json",
			data: `{"apiVersion": "sauron.raitonbl.github.io/v1alpha1", "kind": "Parameters", "spec": {"pods": {"$ref": "replicas"}}}`,
			want: map[string]Parameter{"pods": {Type: types["replicas"]}},
		},
		{
			name: "no spec",
			file: "parameters.yaml",
			data: "apiVersion: sauron.raitonbl.github.io/v1alpha1\nkind: Parameters\n",
			want: map[string]Parameter{},
		},
		{name: "two JSON values", file: "parameters.json", data: `{} {}`, wantErr: "more than one JSON value"},
		{name: "a $ref that is not a name", file: "parameters.yaml", data: "apiVersion: sauron.raitonbl.github.io/v1alpha1\nkind: Parameters\nspec:\n  pods: {$ref: 3}\n", wantErr: `parameter "pods": $ref 3 is not a type's name`},
		{
			name:    "each problem of a definition on its own line, under the parameter's name",
			file:    "parameters.yaml",
			data:    "apiVersion: sauron.raitonbl.github.io/v1alpha1\nkind: Parameters\nspec:\n  env: {type: string, minimum: 1, size: 2}\n",
			wantErr: "parameter \"env\": unknown keywords size\nparameter \"env\": minimum applies only to an integer or a number",
		},
		{
			name:    "a JSON bound in plain decimal",
			file:    "parameters.json",
			data:    `{"apiVersion": "sauron.raitonbl.github.io/v1alpha1", "kind": "Parameters", "spec": {"n": {"type": "number", "maximum": 1000000, "default": 1000000.5}}}`,
			wantErr: `parameter "n": default: 1000000.5: greater than 1000000`,
		},
		{name: "an empty definition", file: "parameters.yaml", data: "apiVersion: sauron.raitonbl.github.io/v1alpha1\nkind: Parameters\nspec:\n  pods: {}\n", wantErr: `parameter "pods": has no definition: a mapping of keywords`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got, err := ReadParameters(tt.file, []byte(tt.data), types)

			// Assert
			if tt.wantErr != "" {
				assert.EqualError(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

const parametersSchemaPath = "../../../api/parameters/v1alpha1/parameters.schema.json"

// Every sample the reader takes follows the schema; each the schema refuses, the reader refuses too.
func TestParametersSchema(t *testing.T) {
	types := map[string]Type{"replicas": {Type: TypeInteger, Maximum: new(5.0)}}
	header := `"apiVersion": "sauron.raitonbl.github.io/v1alpha1", "kind": "Parameters"`
	tests := []struct {
		name       string
		document   string
		wantSchema string
	}{
		{name: "no spec", document: `{` + header + `}`},
		{
			name: "every keyword of each type, and a $ref",
			document: `{` + header + `, "spec": {
				"env": {"type": "string", "enum": ["dev", "prod"], "pattern": "^[a-z]+$", "minLength": 1, "maxLength": 9, "format": "word", "description": "Where.", "examples": ["dev"], "default": "dev"},
				"pods": {"type": "integer", "enum": [1, 2], "minimum": 1, "maximum": 3, "exclusiveMinimum": 0, "exclusiveMaximum": 4, "examples": [2], "default": 1},
				"ratio": {"type": "number", "minimum": 0.5, "default": 0.75},
				"dry_run": {"type": "boolean", "enum": [true, false], "default": false},
				"size": {"$ref": "replicas", "default": 2, "description": "Pods."}
			}}`,
		},
		{name: "another kind", document: `{"apiVersion": "sauron.raitonbl.github.io/v1alpha1", "kind": "Configuration"}`, wantSchema: "value must be 'Parameters'"},
		{name: "a key beside the envelope", document: `{` + header + `, "metadata": {}}`, wantSchema: "additional properties 'metadata' not allowed"},
		{name: "a name that is no parameter's", document: `{` + header + `, "spec": {"my-env": {"type": "string"}}}`, wantSchema: "does not match pattern"},
		{name: "an unknown keyword", document: `{` + header + `, "spec": {"env": {"type": "string", "color": "red"}}}`, wantSchema: "'oneOf' failed"},
		{name: "a keyword of another type", document: `{` + header + `, "spec": {"pods": {"type": "integer", "maxLength": 3}}}`, wantSchema: "'oneOf' failed"},
		{name: "a keyword beside a $ref", document: `{` + header + `, "spec": {"pods": {"$ref": "replicas", "maximum": 3}}}`, wantSchema: "'oneOf' failed"},
		{name: "a default of another type", document: `{` + header + `, "spec": {"flag": {"type": "boolean", "default": "yes"}}}`, wantSchema: "'oneOf' failed"},
	}
	abs, err := filepath.Abs(parametersSchemaPath)
	require.NoError(t, err)
	schema, err := jsonschema.NewCompiler().Compile(abs)
	require.NoError(t, err)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			instance, err := jsonschema.UnmarshalJSON(strings.NewReader(tt.document))
			require.NoError(t, err)

			// Act
			schemaErr := schema.Validate(instance)
			_, readErr := ReadParameters("parameters.json", []byte(tt.document), types)

			// Assert
			if tt.wantSchema == "" {
				require.NoError(t, schemaErr)
				require.NoError(t, readErr)
				return
			}
			assert.ErrorContains(t, schemaErr, tt.wantSchema)
			assert.Error(t, readErr)
		})
	}
}
