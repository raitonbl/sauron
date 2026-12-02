package config

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWebValidate(t *testing.T) {
	cache := ExecutionCache{NumberOfRecords: 10, MaximumDuration: 72 * time.Hour}
	tests := []struct {
		name    string
		web     Web
		wantMsg string
	}{
		{name: "an absolute work directory", web: Web{WorkDirectory: "/srv/collections", Port: 7878, ExecutionCache: cache}},
		{name: "a relative work directory", web: Web{WorkDirectory: "collections", Port: 7878, ExecutionCache: cache}, wantMsg: `web.work_directory "collections": not an absolute path or one under ~/`},
		{name: "no work directory", web: Web{Port: 7878, ExecutionCache: cache}, wantMsg: `web.work_directory "": not an absolute path or one under ~/`},
		{name: "the lowest port", web: Web{WorkDirectory: "/srv/collections", Port: 1, ExecutionCache: cache}},
		{name: "the highest port", web: Web{WorkDirectory: "/srv/collections", Port: 65535, ExecutionCache: cache}},
		{name: "port 0", web: Web{WorkDirectory: "/srv/collections", ExecutionCache: cache}, wantMsg: "web.port 0: must be between 1 and 65535"},
		{name: "a port above 65535", web: Web{WorkDirectory: "/srv/collections", Port: 65536, ExecutionCache: cache}, wantMsg: "web.port 65536: must be between 1 and 65535"},
		{name: "one record kept", web: Web{WorkDirectory: "/srv/collections", Port: 7878, ExecutionCache: ExecutionCache{NumberOfRecords: 1, MaximumDuration: time.Nanosecond}}},
		{name: "no record kept", web: Web{WorkDirectory: "/srv/collections", Port: 7878, ExecutionCache: ExecutionCache{MaximumDuration: time.Hour}}, wantMsg: "web.execution_cache.number_of_records 0: must be at least 1"},
		{name: "no duration", web: Web{WorkDirectory: "/srv/collections", Port: 7878, ExecutionCache: ExecutionCache{NumberOfRecords: 1}}, wantMsg: "web.execution_cache.maximum_duration 0s: must be positive"},
		{name: "a negative duration", web: Web{WorkDirectory: "/srv/collections", Port: 7878, ExecutionCache: ExecutionCache{NumberOfRecords: 1, MaximumDuration: -time.Hour}}, wantMsg: "web.execution_cache.maximum_duration -1h0m0s: must be positive"},
		{name: "a negative port", web: Web{WorkDirectory: "/srv/collections", Port: -1, ExecutionCache: cache}, wantMsg: "web.port -1: must be between 1 and 65535"},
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
