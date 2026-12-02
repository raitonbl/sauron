package mock

import (
	"context"

	"github.com/stretchr/testify/mock"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
)

type MockBasedDownloader struct {
	mock.Mock
}

func (m *MockBasedDownloader) FileIsDownloaded(ctx context.Context, url, alias string, headers []service.Header) (context.Context, error) {
	args := m.Called(ctx, url, alias, headers)
	return nextContext(args, ctx), args.Error(1)
}

func (m *MockBasedDownloader) FileIsDownloadedAgain(ctx context.Context, url, alias string, headers []service.Header) (context.Context, error) {
	args := m.Called(ctx, url, alias, headers)
	return nextContext(args, ctx), args.Error(1)
}
