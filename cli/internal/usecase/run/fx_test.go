package run

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"

	"github.com/delfimarime/hecate/cli/internal/engine/orchestrator"
	orchestratormock "github.com/delfimarime/hecate/cli/internal/engine/orchestrator/mock"
	"github.com/delfimarime/hecate/cli/internal/usecase"
)

func TestNewFxOptions(t *testing.T) {
	// Arrange
	var uc usecase.UseCase[Request, *Result]
	app := fx.New(
		fx.NopLogger,
		fx.Provide(func() orchestrator.Orchestrator { return &orchestratormock.MockBasedOrchestrator{} }),
		NewFxOptions(),
		fx.Populate(&uc),
	)

	// Act
	err := app.Err()

	// Assert
	require.NoError(t, err)
	assert.NotNil(t, uc)
}
