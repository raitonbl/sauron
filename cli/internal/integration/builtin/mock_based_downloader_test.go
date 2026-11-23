package builtin

import (
	"context"
	"io"

	"github.com/stretchr/testify/mock"

	"github.com/delfimarime/sauron/cli/internal/integration/service"
)

// MockBasedDownloader is the testify mock of downloader.
type MockBasedDownloader struct {
	mock.Mock
}

func (m *MockBasedDownloader) Download(ctx context.Context, url string, headers []service.Header, w io.Writer) error {
	return m.Called(ctx, url, headers, w).Error(0)
}
