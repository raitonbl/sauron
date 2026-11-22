package plugin

// MockBasedEngineState is the testify mock of EngineState.
type MockBasedEngineState struct {
	MockBasedValues
}

func (m *MockBasedEngineState) WithWorkflow(w Workflow) error {
	return m.Called(w).Error(0)
}

func (m *MockBasedEngineState) Workflow() (Workflow, bool, error) {
	args := m.Called()
	w, _ := args.Get(0).(Workflow)
	return w, args.Bool(1), args.Error(2)
}

func (m *MockBasedEngineState) GitRef() (GitRef, bool, error) {
	return m.gitRef()
}
