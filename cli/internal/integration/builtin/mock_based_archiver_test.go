package builtin

import (
	"io"

	"github.com/stretchr/testify/mock"

	"github.com/delfimarime/sauron/cli/internal/integration/service"
)

// MockBasedArchiver is the testify mock of archiver.
type MockBasedArchiver struct {
	mock.Mock
}

func (m *MockBasedArchiver) ShouldContain(path string, entries []service.Entry) error {
	return m.Called(path, entries).Error(0)
}

func (m *MockBasedArchiver) ShouldContainExactly(path string, entries []service.Entry) error {
	return m.Called(path, entries).Error(0)
}

func (m *MockBasedArchiver) ShouldNotContain(path string, entries []service.Entry) error {
	return m.Called(path, entries).Error(0)
}

func (m *MockBasedArchiver) ShouldContainEntry(path, entry string) error {
	return m.Called(path, entry).Error(0)
}

func (m *MockBasedArchiver) ShouldNotContainEntry(path, entry string) error {
	return m.Called(path, entry).Error(0)
}

func (m *MockBasedArchiver) Read(path, entry string) ([]byte, error) {
	args := m.Called(path, entry)
	b, _ := args.Get(0).([]byte)
	return b, args.Error(1)
}

func (m *MockBasedArchiver) Extract(path, entry string, w io.Writer) error {
	return m.Called(path, entry, w).Error(0)
}
