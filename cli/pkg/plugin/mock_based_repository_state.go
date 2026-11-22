package plugin

// MockBasedRepositoryState is the testify mock of RepositoryState.
type MockBasedRepositoryState struct {
	MockBasedValues
}

func (m *MockBasedRepositoryState) WithGitRef(ref GitRef) error {
	return m.Called(ref).Error(0)
}

func (m *MockBasedRepositoryState) GitRef() (GitRef, bool, error) {
	return m.gitRef()
}
