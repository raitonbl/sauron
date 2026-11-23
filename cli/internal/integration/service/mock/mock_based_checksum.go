package mock

import (
	"context"

	"github.com/stretchr/testify/mock"

	"github.com/delfimarime/sauron/cli/internal/integration/service"
)

// MockBasedChecksum is the testify mock of service.Checksum.
type MockBasedChecksum struct {
	mock.Mock
}

func (m *MockBasedChecksum) FileShouldHaveChecksum(ctx context.Context, file string, alg service.Algorithm, digest string) error {
	return m.Called(ctx, file, alg, digest).Error(0)
}

func (m *MockBasedChecksum) FileShouldMatchChecksumFile(ctx context.Context, file string, sums service.FileRef) error {
	return m.Called(ctx, file, sums).Error(0)
}

func (m *MockBasedChecksum) ChecksumIsSaved(ctx context.Context, alg service.Algorithm, file, key string) (context.Context, error) {
	args := m.Called(ctx, alg, file, key)
	return nextContext(args, ctx), args.Error(1)
}
