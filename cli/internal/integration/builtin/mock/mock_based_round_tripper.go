package mock

import (
	"net/http"

	"github.com/stretchr/testify/mock"
)

// An expectation returns a responder: it builds the answer per call (a body is read once) or returns the transport error.
type MockBasedRoundTripper struct{ mock.Mock }

func (m *MockBasedRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) {
	return m.Called(r).Get(0).(func(*http.Request) (*http.Response, error))(r)
}
