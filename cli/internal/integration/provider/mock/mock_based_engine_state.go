package mock

import (
	"github.com/stretchr/testify/mock"

	"github.com/delfimarime/hecate/plugin-sdk/step"
)

// MockBasedEngineState is the testify mock of provider.EngineState.
type MockBasedEngineState struct {
	mock.Mock
}

func (m *MockBasedEngineState) GitRef() (step.GitRef, bool) {
	args := m.Called()
	ref, _ := args.Get(0).(step.GitRef)
	return ref, args.Bool(1)
}

func (m *MockBasedEngineState) WithWorkflow(w step.Workflow) error {
	return m.Called(w).Error(0)
}
