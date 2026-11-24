package mock

import (
	"context"

	"github.com/stretchr/testify/mock"

	servicemock "github.com/delfimarime/sauron/cli/internal/integration/service/mock"
)

// Expectations of a contract are set through its field (tk.MockBasedDownloader.On), those
// of Cleanup through tk.On.
type MockBasedToolkit struct {
	mock.Mock
	servicemock.MockBasedDownloader
	servicemock.MockBasedChecksum
	servicemock.MockBasedArchive
	servicemock.MockBasedArtifacts
	servicemock.MockBasedPackages
	servicemock.MockBasedFiles
	servicemock.MockBasedImages
	servicemock.MockBasedCommands
	servicemock.MockBasedContainers
}

func (m *MockBasedToolkit) Cleanup(ctx context.Context) error {
	return m.Called(ctx).Error(0)
}
