package extension

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/raitonbl/sauron/plugin-sdk/protocol/extensionpb"
)

func TestMetadataCheck(t *testing.T) {
	tests := []struct {
		name    string
		in      Metadata
		wantErr []string // every fragment must appear; none when the metadata is accepted
	}{
		{name: "name and version", in: Metadata{Name: "acme-registry", Version: "1.4.0"}},
		{name: "with a description", in: Metadata{Name: "acme-registry", Description: "Checks images.", Version: "1.4.0"}},
		{name: "no name", in: Metadata{Version: "1.4.0"}, wantErr: []string{"extension: metadata: name is required"}},
		{name: "no version", in: Metadata{Name: "acme-registry"}, wantErr: []string{"extension: metadata: version is required"}},
		{name: "a blank name", in: Metadata{Name: "  \t", Version: "1.4.0"}, wantErr: []string{"extension: metadata: name is required"}},
		{name: "a blank version", in: Metadata{Name: "acme-registry", Version: " "}, wantErr: []string{"extension: metadata: version is required"}},
		{name: "neither", in: Metadata{Description: "Checks images."},
			wantErr: []string{"extension: metadata: name is required", "extension: metadata: version is required"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			err := tt.in.check()

			// Assert
			if len(tt.wantErr) == 0 {
				assert.NoError(t, err)
				return
			}
			for _, fragment := range tt.wantErr {
				assert.ErrorContains(t, err, fragment)
			}
		})
	}
}

func TestMetadataEncode(t *testing.T) {
	tests := []struct {
		name string
		in   Metadata
		want *extensionpb.Metadata
	}{
		{name: "every field", in: Metadata{Name: "acme-registry", Description: "Checks images.", Version: "1.4.0", Kind: "image"},
			want: &extensionpb.Metadata{Name: "acme-registry", Description: "Checks images.", Version: "1.4.0", Kind: "image"}},
		{name: "no description", in: Metadata{Name: "acme-registry", Version: "1.4.0"},
			want: &extensionpb.Metadata{Name: "acme-registry", Version: "1.4.0"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := tt.in.encode()

			// Assert
			assert.True(t, proto.Equal(tt.want, got), "got %v", got)
		})
	}
}

// TestMetadataWire pins the field numbers other-language plugins implement.
func TestMetadataWire(t *testing.T) {
	number := func(m protoreflect.MessageDescriptor, field string) protoreflect.FieldNumber {
		return m.Fields().ByName(protoreflect.Name(field)).Number()
	}
	meta := (&extensionpb.Metadata{}).ProtoReflect().Descriptor()
	tests := []struct {
		name string
		got  protoreflect.FieldNumber
		want protoreflect.FieldNumber
	}{
		{name: "Metadata.name", got: number(meta, "name"), want: 1},
		{name: "Metadata.description", got: number(meta, "description"), want: 2},
		{name: "Metadata.version", got: number(meta, "version"), want: 3},
		{name: "Metadata.kind", got: number(meta, "kind"), want: 4},
		{name: "CapabilitiesResponse.metadata", got: number((&extensionpb.CapabilitiesResponse{}).ProtoReflect().Descriptor(), "metadata"), want: 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Assert
			assert.Equal(t, tt.want, tt.got)
		})
	}
}
