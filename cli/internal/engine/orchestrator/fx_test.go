package orchestrator

import (
	"testing"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"

	"github.com/delfimarime/hecate/cli/internal/config"
	"github.com/delfimarime/hecate/cli/internal/engine/executor"
)

func TestNewFxOptions(t *testing.T) {
	// Arrange
	var (
		orch      Orchestrator
		discovery Discovery
	)
	app := fx.New(
		fx.NopLogger,
		fx.Provide(afero.NewMemMapFs, func() executor.Executor { return &executor.MockBasedExecutor{} }),
		fx.Supply(config.Configuration{}),
		NewFxOptions(),
		fx.Populate(&orch, &discovery),
	)

	// Act
	err := app.Err()

	// Assert
	require.NoError(t, err)
	assert.NotNil(t, orch)
	assert.NotNil(t, discovery)
}
