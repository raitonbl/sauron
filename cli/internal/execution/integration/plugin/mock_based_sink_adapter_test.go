package plugin

import (
	"github.com/hashicorp/go-hclog"
	"github.com/stretchr/testify/mock"
)

// The args reach the expectation as one []any.
type MockBasedSinkAdapter struct {
	mock.Mock
}

func (m *MockBasedSinkAdapter) Accept(name string, level hclog.Level, msg string, args ...any) {
	m.Called(name, level, msg, args)
}
