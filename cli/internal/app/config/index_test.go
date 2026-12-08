package config

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const indexHeader = "apiVersion: sauron.raitonbl.github.io/v1\nkind: Project\n"

func TestReadIndex(t *testing.T) {
	types := map[string]Type{"replicas": {Type: TypeInteger, Maximum: new(5.0), Description: "Pods."}}
	tests := []struct {
		name    string
		file    string
		data    string
		want    Index
		wantErr string
	}{
		{
			name: "YAML, every member, a definition and a $ref",
			file: "index.yaml",
			data: indexHeader + "spec:\n  name: Smoke\n  description: the smoke scenarios\n  tags: [smoke, api]\n" +
				"  parameters:\n    env: {type: string, enum: [dev, prod], default: dev}\n    pods: {$ref: replicas, default: 2, description: Pods in production.}\n",
			want: Index{
				Name: "Smoke", Description: "the smoke scenarios", Tags: []string{"smoke", "api"},
				Parameters: map[string]Parameter{
					"env":  {Type: Type{Type: TypeString, Enum: []any{"dev", "prod"}}, Default: "dev"},
					"pods": {Type: Type{Type: TypeInteger, Maximum: new(5.0), Description: "Pods in production."}, Default: 2},
				},
			},
		},
		{
			name: "JSON, a $ref keeps its type's description",
			file: "index.json",
			data: `{"apiVersion": "sauron.raitonbl.github.io/v1", "kind": "Project", "spec": {"parameters": {"pods": {"$ref": "replicas"}}}}`,
			want: Index{Parameters: map[string]Parameter{"pods": {Type: types["replicas"]}}},
		},
		{
			name: "the project's type wins over the configuration's of that name",
			file: "index.yaml",
			data: indexHeader + "spec:\n  types:\n    replicas: {type: integer, maximum: 9}\n    channel: {type: string, enum: [stable, beta]}\n" +
				"  parameters:\n    pods: {$ref: replicas}\n    ch: {$ref: channel, default: beta}\n",
			want: Index{
				Types: map[string]Type{"replicas": {Type: TypeInteger, Maximum: new(9.0)}, "channel": {Type: TypeString, Enum: []any{"stable", "beta"}}},
				Parameters: map[string]Parameter{
					"pods": {Type: Type{Type: TypeInteger, Maximum: new(9.0)}},
					"ch":   {Type: Type{Type: TypeString, Enum: []any{"stable", "beta"}}, Default: "beta"},
				},
			},
		},
		{name: "no spec", file: "index.yaml", data: indexHeader, want: Index{}},
		{name: "not YAML", file: "index.yaml", data: "spec: [unclosed", wantErr: "yaml: line 1: did not find expected ',' or ']'"},
		{name: "two JSON values", file: "index.json", data: `{} {}`, wantErr: "more than one JSON value"},
		{name: "another kind", file: "index.yaml", data: "apiVersion: sauron.raitonbl.github.io/v1\nkind: Parameters\n", wantErr: `kind "Parameters" is not Project`},
		{name: "an unknown member", file: "index.yaml", data: indexHeader + "spec:\n  owner: me\n", wantErr: "spec.owner is not name, description, tags, parameters or types"},
		{name: "a member with no value", file: "index.yaml", data: indexHeader + "spec:\n  description:\n", wantErr: "description has no value"},
		{
			name:    "members of the wrong type, each reported",
			file:    "index.yaml",
			data:    indexHeader + "spec:\n  name: [a]\n  description: 3\n  tags: [a, 1]\n  parameters: [p]\n  types: t\n",
			wantErr: "name [a] is not a text\ndescription 3 is not a text\ntags [a 1] is not a list of texts\ntypes t is not a mapping of type names\nparameters [p] is not a mapping of parameter names",
		},
		{
			name:    "a type named as a built-in, and one with no definition",
			file:    "index.yaml",
			data:    indexHeader + "spec:\n  types:\n    string: {type: string}\n    empty: {}\n",
			wantErr: "type \"empty\": has no definition: a mapping of keywords\ntype \"string\": {string} is a built-in placeholder",
		},
		{
			name:    "a type takes no default",
			file:    "index.yaml",
			data:    indexHeader + "spec:\n  types:\n    channel: {type: string, default: beta}\n",
			wantErr: `type "channel": unknown keywords default`,
		},
		{
			name:    "a $ref to a type neither the project nor the configuration defines",
			file:    "index.yaml",
			data:    indexHeader + "spec:\n  parameters:\n    ch: {$ref: channel}\n",
			wantErr: `parameter "ch": $ref "channel" names no type of the project's or the configuration's types`,
		},
		{name: "a $ref that is not a name", file: "index.yaml", data: indexHeader + "spec:\n  parameters:\n    pods: {$ref: 3}\n", wantErr: `parameter "pods": $ref 3 is not a type's name`},
		{
			name:    "each problem of a definition on its own line, under the parameter's name",
			file:    "index.yaml",
			data:    indexHeader + "spec:\n  parameters:\n    env: {type: string, minimum: 1, size: 2}\n",
			wantErr: "parameter \"env\": unknown keywords size\nparameter \"env\": minimum applies only to an integer or a number",
		},
		{
			name:    "a JSON bound in plain decimal",
			file:    "index.json",
			data:    `{"apiVersion": "sauron.raitonbl.github.io/v1", "kind": "Project", "spec": {"parameters": {"n": {"type": "number", "maximum": 1000000, "default": 1000000.5}}}}`,
			wantErr: `parameter "n": default: 1000000.5: greater than 1000000`,
		},
		{name: "an empty definition", file: "index.yaml", data: indexHeader + "spec:\n  parameters:\n    pods: {}\n", wantErr: `parameter "pods": has no definition: a mapping of keywords`},
		{name: "a parameter name", file: "index.yaml", data: indexHeader + "spec:\n  parameters:\n    my-env: {type: string}\n", wantErr: `parameter "my-env": a name holds letters, digits and underscores only, not starting with a digit`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got, err := ReadIndex(tt.file, []byte(tt.data), types)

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

func TestReadIndexSyntaxError(t *testing.T) {
	// Act
	_, err := ReadIndex("index.json", []byte(`{`), nil)

	// Assert
	assert.ErrorAs(t, err, new(*SyntaxError))
}

func TestReadValues(t *testing.T) {
	header := "apiVersion: sauron.raitonbl.github.io/v1\nkind: Values\n"
	tests := []struct {
		name    string
		file    string
		data    string
		want    map[string]string
		wantErr string
	}{
		{
			name: "YAML, every kind of value as text",
			file: "values.yaml",
			data: header + "spec:\n  env: prod\n  pods: 3\n  ratio: 0.5\n  big: 1000000.0\n  dry_run: true\n",
			want: map[string]string{"env": "prod", "pods": "3", "ratio": "0.5", "big": "1000000", "dry_run": "true"},
		},
		{
			name: "JSON",
			file: "values.json",
			data: `{"apiVersion": "sauron.raitonbl.github.io/v1", "kind": "Values", "spec": {"env": "dev", "n": 1000000}}`,
			want: map[string]string{"env": "dev", "n": "1000000"},
		},
		{name: "no spec", file: "values.yaml", data: header, want: map[string]string{}},
		{name: "not JSON", file: "values.json", data: `[1`, wantErr: "unexpected EOF"},
		{name: "another kind", file: "values.yaml", data: indexHeader, wantErr: `kind "Project" is not Values`},
		{
			name:    "every refused entry",
			file:    "values.yaml",
			data:    header + "spec:\n  my-env: dev\n  list: [a]\n  map: {a: b}\n  none:\n",
			wantErr: "list: [a] is not a string, a number or a boolean\nmap: map[a:b] is not a string, a number or a boolean\nmy-env: a name holds letters, digits and underscores only, not starting with a digit\nnone: has no value",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got, err := ReadValues(tt.file, []byte(tt.data))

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

func TestReadPreset(t *testing.T) {
	tests := []struct {
		name    string
		data    string
		want    map[string]string
		wantErr string
	}{
		{
			name: "every kind of value as text",
			data: "apiVersion: sauron.raitonbl.github.io/v1\nkind: Preset\nspec:\n  env: dev\n  pods: 2\n  dry_run: true\n",
			want: map[string]string{"env": "dev", "pods": "2", "dry_run": "true"},
		},
		{name: "a values file", data: "apiVersion: sauron.raitonbl.github.io/v1\nkind: Values\n", wantErr: `kind "Values" is not Preset`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got, err := ReadPreset("dev.preset.yaml", []byte(tt.data))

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

func compileSchema(t *testing.T, path string) *jsonschema.Schema {
	t.Helper()
	abs, err := filepath.Abs(path)
	require.NoError(t, err)
	schema, err := jsonschema.NewCompiler().Compile(abs)
	require.NoError(t, err)
	return schema
}

// Every sample the reader takes follows the schema; each the schema refuses, the reader refuses too.
func TestProjectSchema(t *testing.T) {
	types := map[string]Type{"replicas": {Type: TypeInteger, Maximum: new(5.0)}}
	header := `"apiVersion": "sauron.raitonbl.github.io/v1", "kind": "Project"`
	tests := []struct {
		name       string
		document   string
		wantSchema string
	}{
		{name: "no spec", document: `{` + header + `}`},
		{
			name: "every member, every keyword of each type, and a $ref",
			document: `{` + header + `, "spec": {
				"name": "Smoke", "description": "Smoke scenarios.", "tags": ["smoke"],
				"types": {"channel": {"type": "string", "enum": ["stable", "beta"], "description": "A channel.", "examples": ["beta"]}},
				"parameters": {
					"env": {"type": "string", "enum": ["dev", "prod"], "pattern": "^[a-z]+$", "minLength": 1, "maxLength": 9, "format": "word", "description": "Where.", "examples": ["dev"], "default": "dev"},
					"pods": {"type": "integer", "enum": [1, 2], "minimum": 1, "maximum": 3, "exclusiveMinimum": 0, "exclusiveMaximum": 4, "examples": [2], "default": 1},
					"ratio": {"type": "number", "minimum": 0.5, "default": 0.75},
					"dry_run": {"type": "boolean", "enum": [true, false], "default": false},
					"size": {"$ref": "replicas", "default": 2, "description": "Pods."},
					"ch": {"$ref": "channel"}
				}
			}}`,
		},
		{name: "another kind", document: `{"apiVersion": "sauron.raitonbl.github.io/v1", "kind": "Parameters"}`, wantSchema: "value must be 'Project'"},
		{name: "a key beside the envelope", document: `{` + header + `, "metadata": {}}`, wantSchema: "additional properties 'metadata' not allowed"},
		{name: "an unknown member", document: `{` + header + `, "spec": {"owner": "me"}}`, wantSchema: "additional properties 'owner' not allowed"},
		{name: "a description that is no text", document: `{` + header + `, "spec": {"description": 3}}`, wantSchema: "got number, want string"},
		{name: "a name that is no parameter's", document: `{` + header + `, "spec": {"parameters": {"my-env": {"type": "string"}}}}`, wantSchema: "does not match pattern"},
		{name: "an unknown keyword", document: `{` + header + `, "spec": {"parameters": {"env": {"type": "string", "color": "red"}}}}`, wantSchema: "'oneOf' failed"},
		{name: "a keyword of another type", document: `{` + header + `, "spec": {"parameters": {"pods": {"type": "integer", "maxLength": 3}}}}`, wantSchema: "'oneOf' failed"},
		{name: "a keyword beside a $ref", document: `{` + header + `, "spec": {"parameters": {"pods": {"$ref": "replicas", "maximum": 3}}}}`, wantSchema: "'oneOf' failed"},
		{name: "a default of another type", document: `{` + header + `, "spec": {"parameters": {"flag": {"type": "boolean", "default": "yes"}}}}`, wantSchema: "'oneOf' failed"},
		{name: "a type with a default", document: `{` + header + `, "spec": {"types": {"channel": {"type": "string", "default": "beta"}}}}`, wantSchema: "'oneOf' failed"},
		{name: "a type with a $ref", document: `{` + header + `, "spec": {"types": {"channel": {"$ref": "replicas"}}}}`, wantSchema: "'oneOf' failed"},
	}
	schema := compileSchema(t, "../../../api/project/v1/project.schema.json")
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			instance, err := jsonschema.UnmarshalJSON(strings.NewReader(tt.document))
			require.NoError(t, err)

			// Act
			schemaErr := schema.Validate(instance)
			_, readErr := ReadIndex("index.json", []byte(tt.document), types)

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

func TestValuesSchema(t *testing.T) {
	header := `"apiVersion": "sauron.raitonbl.github.io/v1", "kind": "Values"`
	tests := []struct {
		name       string
		document   string
		wantSchema string
	}{
		{name: "no spec", document: `{` + header + `}`},
		{name: "a string, a number and a boolean", document: `{` + header + `, "spec": {"env": "dev", "pods": 2, "dry_run": false}}`},
		{name: "another kind", document: `{"apiVersion": "sauron.raitonbl.github.io/v1", "kind": "Project"}`, wantSchema: "value must be 'Values'"},
		{name: "a key beside the envelope", document: `{` + header + `, "metadata": {}}`, wantSchema: "additional properties 'metadata' not allowed"},
		{name: "a name that is no parameter's", document: `{` + header + `, "spec": {"my-env": "dev"}}`, wantSchema: "does not match pattern"},
		{name: "a list", document: `{` + header + `, "spec": {"env": ["dev"]}}`, wantSchema: "got array, want boolean or number or string"},
		{name: "no value", document: `{` + header + `, "spec": {"env": null}}`, wantSchema: "got null, want boolean or number or string"},
	}
	schema := compileSchema(t, "../../../api/project/v1/values.schema.json")
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			instance, err := jsonschema.UnmarshalJSON(strings.NewReader(tt.document))
			require.NoError(t, err)

			// Act
			schemaErr := schema.Validate(instance)
			_, readErr := ReadValues("values.json", []byte(tt.document))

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

func TestPresetSchema(t *testing.T) {
	header := `"apiVersion": "sauron.raitonbl.github.io/v1", "kind": "Preset"`
	tests := []struct {
		name       string
		document   string
		wantSchema string
	}{
		{name: "no spec", document: `{` + header + `}`},
		{name: "a string, a number and a boolean", document: `{` + header + `, "spec": {"env": "dev", "pods": 2, "dry_run": false}}`},
		{name: "another kind", document: `{"apiVersion": "sauron.raitonbl.github.io/v1", "kind": "Values"}`, wantSchema: "value must be 'Preset'"},
		{name: "a name that is no parameter's", document: `{` + header + `, "spec": {"my-env": "dev"}}`, wantSchema: "does not match pattern"},
		{name: "a list", document: `{` + header + `, "spec": {"env": ["dev"]}}`, wantSchema: "got array, want boolean or number or string"},
	}
	schema := compileSchema(t, "../../../api/project/v1/preset.schema.json")
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			instance, err := jsonschema.UnmarshalJSON(strings.NewReader(tt.document))
			require.NoError(t, err)

			// Act
			schemaErr := schema.Validate(instance)
			_, readErr := ReadPreset("dev.preset.json", []byte(tt.document))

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
