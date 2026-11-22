package mock

import (
	"github.com/stretchr/testify/mock"

	"github.com/delfimarime/hecate/plugin-sdk/scenario"
)

// MockBasedEngineState is the testify mock of workflow.EngineState.
type MockBasedEngineState struct {
	mock.Mock
}

func (m *MockBasedEngineState) GitRef() (scenario.GitRef, bool) {
	args := m.Called()
	ref, _ := args.Get(0).(scenario.GitRef)
	return ref, args.Bool(1)
}

func (m *MockBasedEngineState) WithWorkflow(w scenario.Workflow) error {
	return m.Called(w).Error(0)
}
