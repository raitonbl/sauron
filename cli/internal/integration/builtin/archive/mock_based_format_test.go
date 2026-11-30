package archive

import (
	"context"
	"io"

	"github.com/stretchr/testify/mock"
)

// MockBasedFormat is a testify mock of a Format. Open's return value may be a function of
// its arguments, so each walk can read through the operation's ctx and budget.
type MockBasedFormat struct {
	mock.Mock
}

func (m *MockBasedFormat) Name() string {
	return m.Called().String(0)
}

func (m *MockBasedFormat) Detect(ctx context.Context, head []byte) bool {
	return m.Called(ctx, head).Bool(0)
}

func (m *MockBasedFormat) Open(ctx context.Context, r io.ReaderAt, size int64, budget *Budget) (Reader, error) {
	args := m.Called(ctx, r, size, budget)
	if f, ok := args.Get(0).(func(context.Context, io.ReaderAt, int64, *Budget) Reader); ok {
		return f(ctx, r, size, budget), args.Error(1)
	}
	reader, _ := args.Get(0).(Reader)
	return reader, args.Error(1)
}
