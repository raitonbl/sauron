package service

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAlgorithmUnmarshalText(t *testing.T) {
	tests := []struct {
		text    string
		want    Algorithm
		wantErr error
	}{
		{text: "md5", want: AlgorithmMD5},
		{text: "sha1", want: AlgorithmSHA1},
		{text: "sha256", want: AlgorithmSHA256},
		{text: "sha512", want: AlgorithmSHA512},
		{text: "SHA256", wantErr: ErrUnknownAlgorithm},
		{text: "crc32", wantErr: ErrUnknownAlgorithm},
		{text: "", wantErr: ErrUnknownAlgorithm},
	}
	for _, tt := range tests {
		t.Run(tt.text, func(t *testing.T) {
			// Arrange
			var got Algorithm

			// Act
			err := got.UnmarshalText([]byte(tt.text))

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestFileRefUnmarshalText(t *testing.T) {
	tests := []struct {
		name    string
		text    string
		want    FileRef
		wantErr string
	}{
		{name: "an alias", text: "sums", want: FileRef{Alias: "sums"}},
		{name: "an https URL", text: "https://nexus.local/app.sha256", want: FileRef{URL: "https://nexus.local/app.sha256"}},
		{name: "an http URL", text: "http://nexus.local/app.sha256", want: FileRef{URL: "http://nexus.local/app.sha256"}},
		{name: "nothing", text: "", wantErr: "service: file reference: neither an alias nor a URL"},
		{name: "another scheme", text: "ftp://nexus.local/app.sha256", wantErr: `service: file reference "ftp://nexus.local/app.sha256": not an http or https URL`},
		{name: "a URL without a host", text: "https:///app.sha256", wantErr: `service: file reference "https:///app.sha256": not an http or https URL`},
		{name: "credentials, never quoted", text: "https://bob:secret@nexus.local/app.sha256", wantErr: "service: file reference: the URL holds credentials: set them in http.servers"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var got FileRef

			// Act
			err := got.UnmarshalText([]byte(tt.text))

			// Assert
			if tt.wantErr != "" {
				require.ErrorIs(t, err, ErrFileRef)
				assert.EqualError(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestFileRefString(t *testing.T) {
	tests := []struct {
		name string
		ref  FileRef
		want string
	}{
		{name: "an alias", ref: FileRef{Alias: "sums"}, want: "sums"},
		{name: "a URL", ref: FileRef{URL: "https://nexus.local/sums"}, want: "https://nexus.local/sums"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			ref := tt.ref

			// Act
			got := ref.String()

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}
