package builtin

import (
	"context"

	"github.com/stretchr/testify/mock"
)

// MockBasedImageReader is the testify mock of imageReader.
type MockBasedImageReader struct {
	mock.Mock
}

func (m *MockBasedImageReader) Digest(ctx context.Context, image string) (string, error) {
	args := m.Called(ctx, image)
	return args.String(0), args.Error(1)
}

func (m *MockBasedImageReader) Labels(ctx context.Context, image string) (map[string]string, error) {
	args := m.Called(ctx, image)
	labels, _ := args.Get(0).(map[string]string)
	return labels, args.Error(1)
}
