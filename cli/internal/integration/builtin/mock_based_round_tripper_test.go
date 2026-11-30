package builtin

import (
	"net/http"

	"github.com/stretchr/testify/mock"
)

// MockBasedRoundTripper is the remote server a client under test calls. Each expectation
// returns a responder, which builds the answer per call (a body is read once) or returns the
// transport error.
type MockBasedRoundTripper struct{ mock.Mock }

func (m *MockBasedRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) {
	return m.Called(r).Get(0).(func(*http.Request) (*http.Response, error))(r)
}
