package runner

import (
	"context"

	"github.com/stretchr/testify/mock"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

type MockBasedSpanProcessor struct {
	mock.Mock
}

func (m *MockBasedSpanProcessor) OnStart(parent context.Context, s sdktrace.ReadWriteSpan) {
	m.Called(parent, s)
}

func (m *MockBasedSpanProcessor) OnEnd(s sdktrace.ReadOnlySpan) {
	m.Called(s)
}

func (m *MockBasedSpanProcessor) Shutdown(ctx context.Context) error {
	return m.Called(ctx).Error(0)
}

func (m *MockBasedSpanProcessor) ForceFlush(ctx context.Context) error {
	return m.Called(ctx).Error(0)
}
