package app

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"go.uber.org/fx"
)

func TestNewHTTPClient(t *testing.T) {
	transport := &http.Transport{}
	tests := []struct {
		name          string
		options       []func(*http.Client)
		wantTransport http.RoundTripper
	}{
		{name: "a plain client without options"},
		{name: "applies every option", options: []func(*http.Client){func(c *http.Client) { c.Transport = transport }}, wantTransport: transport},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			in := struct {
				fx.In
				Options []func(*http.Client) `group:"http.client"`
			}{Options: tt.options}

			// Act
			c := newHTTPClient(in)

			// Assert
			assert.Equal(t, tt.wantTransport, c.Transport)
			assert.Zero(t, c.Timeout, "the request's ctx bounds it")
		})
	}
}
