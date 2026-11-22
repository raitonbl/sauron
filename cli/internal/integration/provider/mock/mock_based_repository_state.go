package mock

import (
	"github.com/stretchr/testify/mock"

	"github.com/delfimarime/hecate/plugin-sdk/step"
)

// MockBasedRepositoryState is the testify mock of provider.RepositoryState.
type MockBasedRepositoryState struct {
	mock.Mock
}

func (m *MockBasedRepositoryState) WithGitRef(ref step.GitRef) error {
	return m.Called(ref).Error(0)
}
