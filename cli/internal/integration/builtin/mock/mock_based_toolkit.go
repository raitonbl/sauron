package mock

import (
	"context"

	"github.com/stretchr/testify/mock"

	servicemock "github.com/delfimarime/sauron/cli/internal/integration/service/mock"
)

// MockBasedToolkit is the testify mock of builtin.Toolkit: one mock per contract, whose
// expectations are set through its field (tk.MockBasedDownloader.On), and its own for
// Cleanup (tk.On).
type MockBasedToolkit struct {
	mock.Mock
	servicemock.MockBasedDownloader
	servicemock.MockBasedChecksum
	servicemock.MockBasedArchive
	servicemock.MockBasedArtifacts
	servicemock.MockBasedPackages
	servicemock.MockBasedFiles
	servicemock.MockBasedImages
	servicemock.MockBasedRuns
	servicemock.MockBasedContainers
}

func (m *MockBasedToolkit) Cleanup(ctx context.Context) error {
	return m.Called(ctx).Error(0)
}
