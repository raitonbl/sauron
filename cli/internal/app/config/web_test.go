package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWebValidate(t *testing.T) {
	tests := []struct {
		name    string
		web     Web
		wantMsg string
	}{
		{name: "an absolute work directory", web: Web{WorkDirectory: "/srv/collections"}},
		{name: "a relative work directory", web: Web{WorkDirectory: "collections"}, wantMsg: `web.work_directory "collections": not an absolute path or one under ~/`},
		{name: "no work directory", web: Web{}, wantMsg: `web.work_directory "": not an absolute path or one under ~/`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			w := tt.web

			// Act
			err := w.validate()

			// Assert
			if tt.wantMsg == "" {
				require.NoError(t, err)
				return
			}
			assert.EqualError(t, err, tt.wantMsg)
		})
	}
}
