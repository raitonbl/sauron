package builtin

import (
	"github.com/stretchr/testify/mock"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
)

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

func (m *MockBasedHasher) VerifyAgainstChecksumFile(path, checksumFile string) error {
	return m.Called(path, checksumFile).Error(0)
}
