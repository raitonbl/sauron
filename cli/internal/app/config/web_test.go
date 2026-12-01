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
		{name: "an absolute work directory", web: Web{WorkDirectory: "/srv/collections", Port: 7878}},
		{name: "a relative work directory", web: Web{WorkDirectory: "collections", Port: 7878}, wantMsg: `web.work_directory "collections": not an absolute path or one under ~/`},
		{name: "no work directory", web: Web{Port: 7878}, wantMsg: `web.work_directory "": not an absolute path or one under ~/`},
		{name: "the lowest port", web: Web{WorkDirectory: "/srv/collections", Port: 1}},
		{name: "the highest port", web: Web{WorkDirectory: "/srv/collections", Port: 65535}},
		{name: "port 0", web: Web{WorkDirectory: "/srv/collections"}, wantMsg: "web.port 0: must be between 1 and 65535"},
		{name: "a port above 65535", web: Web{WorkDirectory: "/srv/collections", Port: 65536}, wantMsg: "web.port 65536: must be between 1 and 65535"},
		{name: "a negative port", web: Web{WorkDirectory: "/srv/collections", Port: -1}, wantMsg: "web.port -1: must be between 1 and 65535"},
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
