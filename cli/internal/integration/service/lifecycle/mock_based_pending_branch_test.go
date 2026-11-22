package lifecycle

import "github.com/stretchr/testify/mock"

// MockBasedPendingBranch is a testify mock of PendingBranch.
type MockBasedPendingBranch struct {
	mock.Mock
}

func (m *MockBasedPendingBranch) RequireBranchCreated() error {
	return m.Called().Error(0)
}
