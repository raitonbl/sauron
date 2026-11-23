package service

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEcosystemUnmarshalText(t *testing.T) {
	tests := []struct {
		text    string
		want    Ecosystem
		wantErr string
	}{
		{text: "maven", want: EcosystemMaven},
		{text: "npm", want: EcosystemNPM},
		{text: "go", wantErr: `service: unknown package ecosystem: "go"`},
		{text: "go toolchain", wantErr: `service: unknown package ecosystem: "go toolchain"`},
		{text: "Maven", wantErr: `service: unknown package ecosystem: "Maven"`},
		{text: "", wantErr: `service: unknown package ecosystem: ""`},
	}
	for _, tt := range tests {
		t.Run(tt.text, func(t *testing.T) {
			// Arrange
			var got Ecosystem

			// Act
			err := got.UnmarshalText([]byte(tt.text))

			// Assert
			if tt.wantErr != "" {
				require.ErrorIs(t, err, ErrUnknownEcosystem)
				assert.EqualError(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
