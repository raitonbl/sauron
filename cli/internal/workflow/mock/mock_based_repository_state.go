package mock

import (
	"github.com/stretchr/testify/mock"

	"github.com/delfimarime/hecate/plugin-sdk/scenario"
)

// MockBasedRepositoryState is the testify mock of workflow.RepositoryState.
type MockBasedRepositoryState struct {
	mock.Mock
}

func (m *MockBasedRepositoryState) WithGitRef(ref scenario.GitRef) error {
	return m.Called(ref).Error(0)
}
