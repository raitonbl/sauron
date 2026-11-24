package telemetry

import (
	"context"

	"github.com/stretchr/testify/mock"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
)

// MockBasedClient is otlptrace.Client.
type MockBasedClient struct {
	mock.Mock
}

func (m *MockBasedClient) Start(ctx context.Context) error {
	return m.Called(ctx).Error(0)
}

func (m *MockBasedClient) Stop(ctx context.Context) error {
	return m.Called(ctx).Error(0)
}

func (m *MockBasedClient) UploadTraces(ctx context.Context, spans []*tracepb.ResourceSpans) error {
	return m.Called(ctx, spans).Error(0)
}
