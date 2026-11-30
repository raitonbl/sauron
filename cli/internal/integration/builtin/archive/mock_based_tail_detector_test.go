package archive

import (
	"context"
	"io"
)

// MockBasedTailDetector is a testify mock of a Format that is also a tailDetector.
type MockBasedTailDetector struct {
	MockBasedFormat
}

func (m *MockBasedTailDetector) DetectFile(ctx context.Context, r io.ReaderAt, size int64) bool {
	return m.Called(ctx, r, size).Bool(0)
}
