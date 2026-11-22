package extension

import (
	"github.com/stretchr/testify/mock"
)

// MockBasedExtension is a testify mock of an Extension. It has no operation; embed it
// in a type that declares some.
type MockBasedExtension struct {
	mock.Mock
}

func (m *MockBasedExtension) Close() error {
	return m.Called().Error(0)
}
