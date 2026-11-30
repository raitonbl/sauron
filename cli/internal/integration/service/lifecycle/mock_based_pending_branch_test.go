package lifecycle

import "github.com/stretchr/testify/mock"

type MockBasedPendingBranch struct {
	mock.Mock
}

func (m *MockBasedPendingBranch) RequireBranchCreated() error {
	return m.Called().Error(0)
}
