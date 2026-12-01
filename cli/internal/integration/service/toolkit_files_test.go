package service

import (
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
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
		{text: "SHA256", wantErr: errUnknownAlgorithm},
		{text: "crc32", wantErr: errUnknownAlgorithm},
		{text: "", wantErr: errUnknownAlgorithm},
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
		wantErr error
		wantMsg string
	}{
		{name: "an alias", text: "sums", want: FileRef{Alias: "sums"}},
		{name: "an https URL", text: "https://nexus.local/app.sha256", want: FileRef{URL: "https://nexus.local/app.sha256"}},
		{name: "an http URL", text: "http://nexus.local/app.sha256", want: FileRef{URL: "http://nexus.local/app.sha256"}},
		{name: "nothing", text: "", wantErr: ErrInvalidFileRef, wantMsg: "service: file reference: neither an alias nor a URL"},
		{name: "another scheme", text: "ftp://nexus.local/app.sha256", wantErr: ErrInvalidFileRef, wantMsg: `service: file reference "ftp://nexus.local/app.sha256": not an http or https URL`},
		{name: "a URL without a host", text: "https:///app.sha256", wantErr: ErrInvalidFileRef, wantMsg: `service: file reference "https:///app.sha256": not an http or https URL`},
		{name: "credentials, never quoted", text: "https://bob:secret@nexus.local/app.sha256", wantErr: ErrInvalidFileRef, wantMsg: "service: file reference: the URL holds credentials: set them in http.servers"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var got FileRef

			// Act
			err := got.UnmarshalText([]byte(tt.text))

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			if tt.wantErr != nil {
				assert.EqualError(t, err, tt.wantMsg)
				return
			}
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

func TestAlgorithmNew(t *testing.T) {
	tests := []struct {
		alg      Algorithm
		wantSize int
	}{
		{alg: AlgorithmMD5, wantSize: md5.Size},
		{alg: AlgorithmSHA1, wantSize: sha1.Size},
		{alg: AlgorithmSHA256, wantSize: sha256.Size},
		{alg: AlgorithmSHA512, wantSize: sha512.Size},
	}
	for _, tt := range tests {
		t.Run(string(tt.alg), func(t *testing.T) {
			// Act
			h := tt.alg.New()

			// Assert
			require.NotNil(t, h)
			assert.Equal(t, tt.wantSize, h.Size())
		})
	}
	t.Run("every algorithm is covered", func(t *testing.T) {
		for _, alg := range Algorithms {
			assert.NotNil(t, alg.New(), alg)
		}
	})
	t.Run("an unknown algorithm has no hash", func(t *testing.T) {
		// Act
		h := Algorithm("crc32").New()

		// Assert
		assert.Nil(t, h)
	})
}
