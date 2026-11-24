package mock

import (
	"github.com/stretchr/testify/mock"

	"github.com/delfimarime/sauron/plugin-sdk/step"
)

type MockBasedEngineState struct {
	mock.Mock
}

func (m *MockBasedEngineState) Dir() string {
	return m.Called().String(0)
}

func (m *MockBasedEngineState) GitRef() (step.GitRef, bool) {
	args := m.Called()
	ref, _ := args.Get(0).(step.GitRef)
	return ref, args.Bool(1)
}

func (m *MockBasedEngineState) WithWorkflow(w step.Workflow) error {
	return m.Called(w).Error(0)
}
