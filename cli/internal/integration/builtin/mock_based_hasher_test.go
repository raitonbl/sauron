package builtin

import (
	"github.com/stretchr/testify/mock"

	"github.com/delfimarime/sauron/cli/internal/integration/service"
)

// MockBasedHasher is the testify mock of hasher.
type MockBasedHasher struct {
	mock.Mock
}

func (m *MockBasedHasher) Sum(path string, alg service.Algorithm) (string, error) {
	args := m.Called(path, alg)
	return args.String(0), args.Error(1)
}

func (m *MockBasedHasher) Verify(path string, alg service.Algorithm, digest string) error {
	return m.Called(path, alg, digest).Error(0)
}

func (m *MockBasedHasher) VerifyFile(path, sums string) error {
	return m.Called(path, sums).Error(0)
}
