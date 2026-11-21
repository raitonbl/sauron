package runs

import "github.com/stretchr/testify/mock"

// MockBasedPending is a testify mock of Pending.
type MockBasedPending struct {
	mock.Mock
}

func (m *MockBasedPending) RequireBranchCreated() error {
	return m.Called().Error(0)
}
