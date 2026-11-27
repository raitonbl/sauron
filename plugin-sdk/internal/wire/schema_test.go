package wire

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	"github.com/delfimarime/sauron/plugin-sdk/protocol/extensionpb"
)

func TestEncodeSchema(t *testing.T) {
	tests := []struct {
		name   string
		schema Schema
	}{
		{name: "no settings"},
		{
			name: "every type, nested objects and every flag",
			schema: Schema{
				"url":     {Type: TypeString, Required: true, Description: "The server."},
				"retries": {Type: TypeNumber},
				"verbose": {Type: TypeBool},
				"hosts":   {Type: TypeStringList, Description: "The hosts to try."},
				"auth": {Type: TypeObject, Required: true, Attributes: Schema{
					"token": {Type: TypeString, Required: true, Sensitive: true},
					"tls": {Type: TypeObject, Attributes: Schema{
						"insecure": {Type: TypeBool},
						"pin":      {Type: TypeNumber, Sensitive: true},
					}},
				}},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			schema := tt.schema

			// Act
			encoded := EncodeSchema(schema)
			got, err := DecodeSchema(encoded)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.schema, got)
		})
	}
}

func TestEncodeSchemaWireForm(t *testing.T) {
	// Arrange
	schema := Schema{"auth": {Type: TypeObject, Required: true, Description: "How to log in.", Attributes: Schema{
		"token": {Type: TypeString, Sensitive: true},
	}}}

	// Act
	got := EncodeSchema(schema)

	// Assert
	want := &extensionpb.CapabilitiesResponse{Schema: map[string]*extensionpb.Attribute{
		"auth": {Type: extensionpb.Attribute_TYPE_OBJECT, Required: true, Description: "How to log in.", Attributes: map[string]*extensionpb.Attribute{
			"token": {Type: extensionpb.Attribute_TYPE_STRING, Sensitive: true},
		}},
	}}
	assert.True(t, proto.Equal(want, &extensionpb.CapabilitiesResponse{Schema: got}), "got %v", got)
}

func TestDecodeSchema(t *testing.T) {
	tests := []struct {
		name string
		in   map[string]*extensionpb.Attribute
		want string
	}{
		{
			name: "an attribute with no type",
			in:   map[string]*extensionpb.Attribute{"url": {}},
			want: `schema: attribute "url": no type`,
		},
		{
			name: "an attribute of a type this version does not know",
			in:   map[string]*extensionpb.Attribute{"url": {Type: 9}},
			want: `schema: attribute "url": unknown type 9`,
		},
		{
			name: "a nil attribute",
			in:   map[string]*extensionpb.Attribute{"url": nil},
			want: `schema: attribute "url": no type`,
		},
		{
			name: "a name that is no setting key",
			in:   map[string]*extensionpb.Attribute{"Auth-Token": {Type: extensionpb.Attribute_TYPE_STRING}},
			want: `schema: attribute "Auth-Token": a name is [a-z][a-z0-9_]*`,
		},
		{
			name: "a sensitive list",
			in:   map[string]*extensionpb.Attribute{"hosts": {Type: extensionpb.Attribute_TYPE_STRING_LIST, Sensitive: true}},
			want: `schema: attribute "hosts": a list of strings cannot be sensitive`,
		},
		{
			name: "attributes on a scalar, deep in an object",
			in: map[string]*extensionpb.Attribute{"auth": {Type: extensionpb.Attribute_TYPE_OBJECT, Attributes: map[string]*extensionpb.Attribute{
				"token": {Type: extensionpb.Attribute_TYPE_STRING, Attributes: map[string]*extensionpb.Attribute{"x": {Type: extensionpb.Attribute_TYPE_BOOL}}},
			}}},
			want: `schema: attribute "auth.token": a string has no attributes`,
		},
		{
			name: "two settings that read one variable",
			in: map[string]*extensionpb.Attribute{
				"auth_token": {Type: extensionpb.Attribute_TYPE_STRING},
				"auth":       {Type: extensionpb.Attribute_TYPE_OBJECT, Attributes: map[string]*extensionpb.Attribute{"token": {Type: extensionpb.Attribute_TYPE_STRING}}},
			},
			want: `schema: attributes "auth.token" and "auth_token" read one variable, SAURON_PLUGIN_<NAME>_AUTH_TOKEN`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			in := tt.in

			// Act
			got, err := DecodeSchema(in)

			// Assert
			require.EqualError(t, err, tt.want)
			assert.Nil(t, got)
		})
	}
}

func TestCheckSchema(t *testing.T) {
	tests := []struct {
		name   string
		schema Schema
		want   string
	}{
		{name: "no settings"},
		{name: "a required sensitive scalar of each kind", schema: Schema{
			"token": {Type: TypeString, Required: true, Sensitive: true},
			"pin":   {Type: TypeNumber, Sensitive: true},
			"debug": {Type: TypeBool, Sensitive: true},
		}},
		{name: "an optional object with required members", schema: Schema{
			"auth": {Type: TypeObject, Attributes: Schema{"user": {Type: TypeString, Required: true}}},
		}},
		{name: "no type", schema: Schema{"url": {}}, want: `schema: attribute "url": no type`},
		{name: "an unknown type", schema: Schema{"url": {Type: 6}}, want: `schema: attribute "url": unknown type 6`},
		{name: "an empty name", schema: Schema{"": {Type: TypeString}}, want: `schema: attribute "": a name is [a-z][a-z0-9_]*`},
		{name: "a name with a dot", schema: Schema{"auth.token": {Type: TypeString}}, want: `schema: attribute "auth.token": a name is [a-z][a-z0-9_]*`},
		{name: "a name in capitals", schema: Schema{"Token": {Type: TypeString}}, want: `schema: attribute "Token": a name is [a-z][a-z0-9_]*`},
		{name: "a name that starts with a digit", schema: Schema{"2fa": {Type: TypeString}}, want: `schema: attribute "2fa": a name is [a-z][a-z0-9_]*`},
		{
			name:   "a sensitive list",
			schema: Schema{"hosts": {Type: TypeStringList, Sensitive: true}},
			want:   `schema: attribute "hosts": a list of strings cannot be sensitive`,
		},
		{
			name:   "a sensitive object",
			schema: Schema{"auth": {Type: TypeObject, Sensitive: true, Attributes: Schema{"user": {Type: TypeString}}}},
			want:   `schema: attribute "auth": an object cannot be sensitive`,
		},
		{
			name:   "an object with no attributes",
			schema: Schema{"auth": {Type: TypeObject}},
			want:   `schema: attribute "auth": an object has at least one attribute`,
		},
		{
			name:   "attributes on a list",
			schema: Schema{"hosts": {Type: TypeStringList, Attributes: Schema{"x": {Type: TypeString}}}},
			want:   `schema: attribute "hosts": a list of strings has no attributes`,
		},
		{
			name:   "every fault of one attribute",
			schema: Schema{"Hosts": {Type: TypeStringList, Sensitive: true, Attributes: Schema{"x": {Type: TypeString}}}},
			want: "schema: attribute \"Hosts\": a name is [a-z][a-z0-9_]*\n" +
				"schema: attribute \"Hosts\": a list of strings cannot be sensitive\n" +
				"schema: attribute \"Hosts\": a list of strings has no attributes",
		},
		{
			name:   "no type, and so no other check of its type",
			schema: Schema{"Url": {Sensitive: true, Attributes: Schema{"x": {Type: TypeString}}}},
			want:   "schema: attribute \"Url\": a name is [a-z][a-z0-9_]*\nschema: attribute \"Url\": no type",
		},
		{
			name: "two settings that read one variable",
			schema: Schema{
				"auth_token": {Type: TypeString},
				"auth":       {Type: TypeObject, Attributes: Schema{"token": {Type: TypeString, Sensitive: true}}},
			},
			want: `schema: attributes "auth.token" and "auth_token" read one variable, SAURON_PLUGIN_<NAME>_AUTH_TOKEN`,
		},
		{
			name: "three settings that read one variable, a list among them",
			schema: Schema{
				"a_b_c": {Type: TypeString},
				"a":     {Type: TypeObject, Attributes: Schema{"b_c": {Type: TypeString}}},
				"a_b":   {Type: TypeObject, Attributes: Schema{"c": {Type: TypeStringList}}},
			},
			want: `schema: attributes "a.b_c", "a_b.c" and "a_b_c" read one variable, SAURON_PLUGIN_<NAME>_A_B_C`,
		},
		{
			name: "two objects of one variable, their members apart",
			schema: Schema{
				"a_b": {Type: TypeObject, Attributes: Schema{"c": {Type: TypeString}}},
				"a":   {Type: TypeObject, Attributes: Schema{"b": {Type: TypeObject, Attributes: Schema{"d": {Type: TypeString}}}}},
			},
		},
		{
			name: "every fault, by path",
			schema: Schema{
				"b": {Type: TypeObject, Attributes: Schema{"Y": {Type: TypeString}, "x": {}}},
				"a": {Type: TypeNumber, Attributes: Schema{"z": {Type: TypeString}}},
			},
			want: "schema: attribute \"a\": a number has no attributes\n" +
				"schema: attribute \"b.Y\": a name is [a-z][a-z0-9_]*\n" +
				"schema: attribute \"b.x\": no type",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			schema := tt.schema

			// Act
			err := CheckSchema(schema)

			// Assert
			if tt.want == "" {
				require.NoError(t, err)
				return
			}
			require.EqualError(t, err, tt.want)
		})
	}
}

func TestAttributeTypeString(t *testing.T) {
	tests := []struct {
		name string
		typ  AttributeType
		want string
	}{
		{name: "string", typ: TypeString, want: "a string"},
		{name: "number", typ: TypeNumber, want: "a number"},
		{name: "bool", typ: TypeBool, want: "a bool"},
		{name: "list of strings", typ: TypeStringList, want: "a list of strings"},
		{name: "object", typ: TypeObject, want: "an object"},
		{name: "unknown", typ: 7, want: "type 7"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			typ := tt.typ

			// Act
			got := typ.String()

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}
