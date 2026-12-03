package mock

import (
	"github.com/stretchr/testify/mock"

	"github.com/raitonbl/sauron/plugin-sdk/step"
)

type MockBasedRepositoryState struct {
	mock.Mock
}

func (m *MockBasedRepositoryState) SetGitRef(ref step.GitRef) error {
	return m.Called(ref).Error(0)
}

func (m *MockBasedRepositoryState) CommitMessage() string {
	return m.Called().String(0)
}

func (m *MockBasedRepositoryState) SetCommit(sha, url string) error {
	return m.Called(sha, url).Error(0)
}
