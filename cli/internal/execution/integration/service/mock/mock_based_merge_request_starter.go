package mock

import (
	"context"

	"github.com/stretchr/testify/mock"
)

type MockBasedMergeRequestStarter struct {
	mock.Mock
}

func (m *MockBasedMergeRequestStarter) WorkflowIsStartedOnMergeRequest(ctx context.Context) (context.Context, error) {
	args := m.Called(ctx)
	return nextContext(args, ctx), args.Error(1)
}
