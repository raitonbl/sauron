package mock

import "github.com/stretchr/testify/mock"

// MockBasedFileState is the testify mock of service.FileState.
type MockBasedFileState struct {
	mock.Mock
}

func (m *MockBasedFileState) Dir() string {
	return m.Called().String(0)
}

func (m *MockBasedFileState) GetFile(name string) (string, error) {
	args := m.Called(name)
	return args.String(0), args.Error(1)
}

func (m *MockBasedFileState) SetFile(name, path string) error {
	return m.Called(name, path).Error(0)
}
