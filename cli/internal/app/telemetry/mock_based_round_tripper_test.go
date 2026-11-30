package telemetry

import (
	"net/http"

	"github.com/stretchr/testify/mock"
)

// An expectation returns the response and the error, or a func that answers the request.
type MockBasedRoundTripper struct {
	mock.Mock
}

func (m *MockBasedRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) {
	args := m.Called(r)
	if respond, ok := args.Get(0).(func(*http.Request) (*http.Response, error)); ok {
		return respond(r)
	}
	resp, _ := args.Get(0).(*http.Response)
	return resp, args.Error(1)
}
