package extension

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
)

func TestHTTPClient(t *testing.T) {
	tests := []struct {
		name        string
		base        *http.Client
		wantTimeout time.Duration
	}{
		{name: "the default client"},
		{name: "keeps the base client's settings", base: &http.Client{Timeout: 3 * time.Second}, wantTimeout: 3 * time.Second},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			base := tt.base

			// Act
			got := HTTPClient(base)

			// Assert
			assert.IsType(t, &otelhttp.Transport{}, got.Transport)
			assert.Equal(t, tt.wantTimeout, got.Timeout)
			if base != nil {
				assert.Nil(t, base.Transport, "the base client is left as it was")
			}
		})
	}
}
