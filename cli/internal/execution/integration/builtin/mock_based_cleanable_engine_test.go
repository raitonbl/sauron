package builtin

import (
	"context"

	"github.com/stretchr/testify/mock"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/lifecycle"
	servicemock "github.com/raitonbl/sauron/cli/internal/execution/integration/service/mock"
)

type MockBasedCleanableEngine struct {
	mock.Mock
	servicemock.MockBasedEngine
	servicemock.MockBasedArtifactSource
}

func (m *MockBasedCleanableEngine) Cleanup(ctx context.Context, opts lifecycle.UndoOptions) error {
	return m.Called(ctx, opts).Error(0)
}
