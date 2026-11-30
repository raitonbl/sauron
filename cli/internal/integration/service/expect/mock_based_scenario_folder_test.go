package expect

import "github.com/stretchr/testify/mock"

type MockBasedScenarioFolder struct {
	mock.Mock
}

func (m *MockBasedScenarioFolder) Dir() string {
	return m.Called().String(0)
}
