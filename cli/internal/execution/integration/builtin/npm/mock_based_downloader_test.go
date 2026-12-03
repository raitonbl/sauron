package npm

import (
	"context"
	"io"

	"github.com/stretchr/testify/mock"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
)

// An expectation returns the error, or a func that writes the file to w.
type MockBasedDownloader struct {
	mock.Mock
}

func (m *MockBasedDownloader) DownloadAuthorized(ctx context.Context, url, authorization string, headers []service.Header, w io.Writer) error {
	args := m.Called(ctx, url, authorization, headers, w)
	if write, ok := args.Get(0).(func(io.Writer) error); ok {
		return write(w)
	}
	return args.Error(0)
}
