package step

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCheckKey(t *testing.T) {
	tests := []struct {
		key     string
		wantErr bool
	}{
		{key: "tag"},
		{key: "_private"},
		{key: "Build_42"},
		{key: "", wantErr: true},
		{key: "42build", wantErr: true},
		{key: "my-tag", wantErr: true},
		{key: "a.b", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.key, func(t *testing.T) {
			// Act
			err := CheckKey(tt.key)

			// Assert
			if tt.wantErr {
				assert.ErrorIs(t, err, ErrKey)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}
