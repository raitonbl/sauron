package archive

import (
	"io"

	"github.com/stretchr/testify/mock"
)

// MockBasedReader is a testify mock of a Reader, and of an io.Reader so an entry's content
// can be one too. Walk's return value may be a function of fn.
type MockBasedReader struct {
	mock.Mock
}

func (m *MockBasedReader) Walk(fn func(e Entry, content io.Reader) error) error {
	ret := m.Called(fn).Get(0)
	if walk, ok := ret.(func(func(Entry, io.Reader) error) error); ok {
		return walk(fn)
	}
	err, _ := ret.(error)
	return err
}

func (m *MockBasedReader) Close() error {
	return m.Called().Error(0)
}

func (m *MockBasedReader) Read(p []byte) (int, error) {
	args := m.Called(p)
	return args.Int(0), args.Error(1)
}
