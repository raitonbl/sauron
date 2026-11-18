package executor

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"
	"go.uber.org/zap"
)

func TestNewFxOptions(t *testing.T) {
	// Arrange
	var exec Executor
	app := fx.New(fx.NopLogger, fx.Supply(zap.NewNop()), NewFxOptions(), fx.Populate(&exec))

	// Act
	err := app.Err()

	// Assert
	require.NoError(t, err)
	assert.NotNil(t, exec)
}
