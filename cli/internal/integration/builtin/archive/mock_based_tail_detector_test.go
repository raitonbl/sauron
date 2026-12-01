package archive

import (
	"context"
	"io"
)

type MockBasedTailDetector struct {
	MockBasedFormat
}

func (m *MockBasedTailDetector) DetectFile(ctx context.Context, r io.ReaderAt, size int64) bool {
	return m.Called(ctx, r, size).Bool(0)
}
