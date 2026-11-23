package mock

import "github.com/stretchr/testify/mock"

// MockBasedValueState is the testify mock of service.ValueState.
type MockBasedValueState struct {
	mock.Mock
}

func (m *MockBasedValueState) Set(key string, value any) error {
	return m.Called(key, value).Error(0)
}
