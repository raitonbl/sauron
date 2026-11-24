package mock

import (
	"github.com/stretchr/testify/mock"

	"github.com/delfimarime/sauron/plugin-sdk/step"
)

type MockBasedRepositoryState struct {
	mock.Mock
}

func (m *MockBasedRepositoryState) WithGitRef(ref step.GitRef) error {
	return m.Called(ref).Error(0)
}
