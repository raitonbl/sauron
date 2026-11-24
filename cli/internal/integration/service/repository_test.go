package service

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPackageEcosystemUnmarshalText(t *testing.T) {
	tests := []struct {
		text    string
		want    PackageEcosystem
		wantErr error
		wantMsg string
	}{
		{text: "maven", want: PackageEcosystemMaven},
		{text: "npm", want: PackageEcosystemNPM},
		{text: "go", wantErr: ErrUnknownEcosystem, wantMsg: `service: unknown ecosystem: "go"`},
		{text: "go toolchain", wantErr: ErrUnknownEcosystem, wantMsg: `service: unknown ecosystem: "go toolchain"`},
		{text: "Maven", wantErr: ErrUnknownEcosystem, wantMsg: `service: unknown ecosystem: "Maven"`},
		{text: "", wantErr: ErrUnknownEcosystem, wantMsg: `service: unknown ecosystem: ""`},
	}
	for _, tt := range tests {
		t.Run(tt.text, func(t *testing.T) {
			// Arrange
			var got PackageEcosystem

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

func TestPackageEcosystemsListsEveryConstant(t *testing.T) {
	// Act
	got := PackageEcosystems

	// Assert
	assert.Equal(t, []PackageEcosystem{PackageEcosystemMaven, PackageEcosystemNPM}, got)
}
