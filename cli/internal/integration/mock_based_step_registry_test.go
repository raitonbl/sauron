package integration

import "github.com/stretchr/testify/mock"

type MockBasedStepRegistry struct {
	mock.Mock
}

func (m *MockBasedStepRegistry) Step(expr, stepFunc any) {
	m.Called(expr, stepFunc)
}
