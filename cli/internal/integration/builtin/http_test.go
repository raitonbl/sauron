package builtin

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNewHTTPClient(t *testing.T) {
	// Arrange
	transport := &http.Transport{}

	// Act
	c := newHTTPClient(transport)

	// Assert
	assert.Same(t, transport, c.Transport)
	assert.Zero(t, c.Timeout, "the request's ctx bounds it")
}
