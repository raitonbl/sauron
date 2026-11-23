package mock

import (
	servicemock "github.com/delfimarime/sauron/cli/internal/integration/service/mock"
)

// MockBasedToolkit is the testify mock of builtin.Toolkit: one mock per contract, whose
// expectations are set through its field (tk.MockBasedDownloader.On).
type MockBasedToolkit struct {
	servicemock.MockBasedDownloader
	servicemock.MockBasedChecksum
	servicemock.MockBasedArchive
	servicemock.MockBasedArtifacts
}
