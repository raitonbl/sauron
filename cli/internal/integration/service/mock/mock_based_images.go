package mock

import (
	"context"

	"github.com/stretchr/testify/mock"

	"github.com/delfimarime/sauron/cli/internal/integration/service"
)

// MockBasedImages is the testify mock of service.Images.
type MockBasedImages struct {
	mock.Mock
}

func (m *MockBasedImages) ImageShouldExist(ctx context.Context, image string) error {
	return m.Called(ctx, image).Error(0)
}

func (m *MockBasedImages) ImageShouldNotExist(ctx context.Context, image string) error {
	return m.Called(ctx, image).Error(0)
}

func (m *MockBasedImages) ImageShouldHaveLabels(ctx context.Context, image string, labels []service.Label) error {
	return m.Called(ctx, image, labels).Error(0)
}

func (m *MockBasedImages) ImageShouldBeImage(ctx context.Context, image, other string) error {
	return m.Called(ctx, image, other).Error(0)
}

func (m *MockBasedImages) ImageDigestIsSaved(ctx context.Context, image, key string) (context.Context, error) {
	args := m.Called(ctx, image, key)
	return nextContext(args, ctx), args.Error(1)
}
