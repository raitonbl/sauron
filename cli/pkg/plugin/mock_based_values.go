package plugin

import "github.com/stretchr/testify/mock"

// MockBasedValues is the testify mock of Values, embedded by the State mocks.
type MockBasedValues struct {
	mock.Mock
}

func (m *MockBasedValues) Get(key string, out any) error {
	return m.Called(key, out).Error(0)
}

func (m *MockBasedValues) Set(key string, value any) error {
	return m.Called(key, value).Error(0)
}

func (m *MockBasedValues) Unset(key string) error {
	return m.Called(key).Error(0)
}

func (m *MockBasedValues) Snapshot() (map[string]any, error) {
	args := m.Called()
	values, _ := args.Get(0).(map[string]any)
	return values, args.Error(1)
}

// gitRef answers GitRef for the State mocks that embed it.
func (m *MockBasedValues) gitRef() (GitRef, bool, error) {
	args := m.MethodCalled("GitRef")
	ref, _ := args.Get(0).(GitRef)
	return ref, args.Bool(1), args.Error(2)
}
